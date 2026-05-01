package mec

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// Options controls a download run.
type Options struct {
	MECID     string
	BaseDir   string
	Year      int
	Max       int
	Headed    bool
	ChromeBin string
	Verbose   bool
}

// Result summarizes a download run.
type Result struct {
	MECID      string
	Downloaded int
	Skipped    int
	YearsTried int
	Failures   int
	OutputDir  string
}

// DownloadCommittee runs the full pipeline for one MECID.
func DownloadCommittee(opts Options) (*Result, error) {
	if opts.MECID == "" {
		return nil, fmt.Errorf("MECID is required")
	}
	if opts.BaseDir == "" {
		opts.BaseDir = "./PDFs"
	}
	if opts.ChromeBin == "" {
		bin, err := FindChrome()
		if err != nil {
			return nil, err
		}
		opts.ChromeBin = bin
	}

	outDir := filepath.Join(opts.BaseDir, opts.MECID)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir %s: %w", outDir, err)
	}
	existing, err := existingReportIDs(outDir)
	if err != nil {
		return nil, err
	}

	res := &Result{MECID: opts.MECID, OutputDir: outDir}

	l := launcher.New().Bin(opts.ChromeBin).Headless(!opts.Headed).
		Set("disable-blink-features", "AutomationControlled").
		Set("no-sandbox").
		Set("disable-dev-shm-usage")
	wsURL, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("launch chrome: %w", err)
	}
	defer l.Cleanup()

	browser := rod.New().ControlURL(wsURL)
	if err := browser.Connect(); err != nil {
		return nil, fmt.Errorf("connect chrome: %w", err)
	}
	defer browser.MustClose()

	browser.MustIgnoreCertErrors(true)

	page, err := browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return nil, fmt.Errorf("new page: %w", err)
	}
	_, _ = page.EvalOnNewDocument(`Object.defineProperty(navigator,'webdriver',{get:()=>undefined});`)
	_ = page.SetUserAgent(&proto.NetworkSetUserAgentOverride{
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
			"(KHTML, like Gecko) Chrome/127.0.0.0 Safari/537.36",
	})

	nav := NewNavigator(page)

	logf := func(f string, a ...any) {
		fmt.Printf(f+"\n", a...)
	}
	logf("MECID: %s", opts.MECID)
	logf("Out:   %s", outDir)
	logf("Existing: %d reports already present", len(existing))

	logf("\n1. Search")
	if err := nav.SearchByMECID(opts.MECID); err != nil {
		return res, err
	}
	if err := nav.EnsureCommitteePage(opts.MECID); err != nil {
		return res, err
	}
	if err := nav.OpenReportsTab(); err != nil {
		return res, err
	}

	years, err := nav.Years()
	if err != nil {
		return res, err
	}
	if opts.Year != 0 {
		years = filterYears(years, opts.Year)
	}
	logf("\n2. Years: %v", years)
	if len(years) == 0 {
		return res, nil
	}

	for _, year := range years {
		logf("\n3. Year %d", year)
		res.YearsTried++
		if err := nav.ExpandYear(year); err != nil {
			logf("   skip (%v)", err)
			continue
		}
		ids, err := nav.ReportIDs()
		if err != nil {
			logf("   skip (%v)", err)
			continue
		}
		logf("   rids: %v", ids)
		for _, rid := range ids {
			if existing[rid] {
				res.Skipped++
				continue
			}
			if opts.Max != 0 && res.Downloaded >= opts.Max {
				logf("   max %d hit", opts.Max)
				return res, nil
			}
			ok, err := downloadReport(browser, nav, opts.MECID, year, rid, outDir)
			if err != nil {
				logf("   %s: error %v", rid, err)
				res.Failures++
			} else if ok {
				existing[rid] = true
				res.Downloaded++
			}
			hd(2, 4)
		}
		hd(6, 12)
	}

	logf("\nDONE: downloaded=%d skipped=%d failures=%d", res.Downloaded, res.Skipped, res.Failures)
	return res, nil
}

// downloadReport orchestrates a single report click-and-fetch.
func downloadReport(browser *rod.Browser, nav *Navigator, mecid string, year int, rid, outDir string) (bool, error) {
	name := fmt.Sprintf("%s_%d_Step8_%s.pdf", mecid, year, rid)
	target := filepath.Join(outDir, name)

	popup, err := nav.ClickReportLink(rid)
	if err != nil {
		return false, err
	}
	defer popup.Close()

	deadline := time.Now().Add(30 * time.Second)
	var finalURL string
	for time.Now().Before(deadline) {
		info, err := popup.Info()
		if err == nil && strings.Contains(info.URL, "Generator.aspx") {
			finalURL = info.URL
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if finalURL == "" {
		return false, fmt.Errorf("popup URL never resolved")
	}

	cookies, err := browser.GetCookies()
	if err != nil {
		return false, fmt.Errorf("get cookies: %w", err)
	}
	client := newClient(cookies)

	deadline = time.Now().Add(60 * time.Second)
	attempt := 0
	for time.Now().Before(deadline) {
		attempt++
		body, status, err := httpGet(client, finalURL)
		if err != nil {
			fmt.Printf("      try %d err: %v\n", attempt, err)
			time.Sleep(3 * time.Second)
			continue
		}
		if status != 200 {
			fmt.Printf("      try %d http %d\n", attempt, status)
			time.Sleep(3 * time.Second)
			continue
		}
		if bytes.HasPrefix(body, []byte("%PDF-")) {
			if err := os.WriteFile(target, body, 0o644); err != nil {
				return false, fmt.Errorf("write pdf: %w", err)
			}
			fmt.Printf("   %s OK %d bytes (try %d)\n", rid, len(body), attempt)
			return true, nil
		}
		fmt.Printf("      try %d not pdf yet (%d bytes)\n", attempt, len(body))
		time.Sleep(3 * time.Second)
	}
	return false, fmt.Errorf("timeout fetching PDF for %s", rid)
}

func newClient(cookies []*proto.NetworkCookie) *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &cookieTransport{base: http.DefaultTransport, cookies: cookies},
	}
}

type cookieTransport struct {
	base    http.RoundTripper
	cookies []*proto.NetworkCookie
}

func (ct *cookieTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var pairs []string
	for _, c := range ct.cookies {
		if strings.Contains(req.URL.Host, strings.TrimPrefix(c.Domain, ".")) {
			pairs = append(pairs, c.Name+"="+c.Value)
		}
	}
	if len(pairs) > 0 {
		req.Header.Set("Cookie", strings.Join(pairs, "; "))
	}
	req.Header.Set("User-Agent",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "+
			"(KHTML, like Gecko) Chrome/127.0.0.0 Safari/537.36")
	return ct.base.RoundTrip(req)
}

func httpGet(client *http.Client, url string) ([]byte, int, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func existingReportIDs(dir string) (map[string]bool, error) {
	out := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	re := regexp.MustCompile(`(\d{5,})\.pdf$`)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := re.FindStringSubmatch(e.Name())
		if len(m) > 1 {
			out[m[1]] = true
		}
	}
	return out, nil
}

func filterYears(years []int, only int) []int {
	for _, y := range years {
		if y == only {
			return []int{y}
		}
	}
	return nil
}

func atoiSafe(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
