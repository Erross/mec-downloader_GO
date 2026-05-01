package mec

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
)

// Navigator wraps a Rod page and provides MEC-specific navigation primitives.
type Navigator struct {
	page *rod.Page
}

func NewNavigator(p *rod.Page) *Navigator {
	return &Navigator{page: p}
}

// hd applies a short human-like delay between actions. Captcha avoidance.
func hd(min, max float64) {
	d := min + rand.Float64()*(max-min)
	time.Sleep(time.Duration(d * float64(time.Second)))
}

// SearchByMECID navigates to the search page, fills the MECID, and clicks search.
func (n *Navigator) SearchByMECID(mecid string) error {
	const searchURL = "https://mec.mo.gov/MEC/Campaign_Finance/CFSearch.aspx"
	if err := n.page.Navigate(searchURL); err != nil {
		return fmt.Errorf("navigate search: %w", err)
	}
	if err := n.page.WaitLoad(); err != nil {
		return fmt.Errorf("wait load: %w", err)
	}
	hd(2, 4)

	mecidInput, err := n.page.Element(`input[name='ctl00$ctl00$ContentPlaceHolder$ContentPlaceHolder1$txtMECID']`)
	if err != nil {
		return fmt.Errorf("find MECID input: %w", err)
	}
	if err := mecidInput.Input(mecid); err != nil {
		return fmt.Errorf("fill MECID: %w", err)
	}
	hd(1, 2)

	btn, err := n.page.Element(`input[name='ctl00$ctl00$ContentPlaceHolder$ContentPlaceHolder1$btnSearch']`)
	if err != nil {
		return fmt.Errorf("find search button: %w", err)
	}
	if err := btn.Click("left", 1); err != nil {
		return fmt.Errorf("click search: %w", err)
	}
	hd(3, 5)
	return n.page.WaitLoad()
}

// EnsureCommitteePage handles the case where search returns a results list.
func (n *Navigator) EnsureCommitteePage(mecid string) error {
	if _, err := n.page.Timeout(5 * time.Second).ElementR("a", `^Reports$`); err == nil {
		return nil
	}
	links, err := n.page.Elements(`#ContentPlaceHolder_ContentPlaceHolder1_gvResults a`)
	if err != nil {
		return fmt.Errorf("find result links: %w", err)
	}
	for _, link := range links {
		txt, err := link.Text()
		if err != nil {
			continue
		}
		if strings.TrimSpace(txt) == mecid {
			if err := link.Click("left", 1); err != nil {
				return fmt.Errorf("click MECID: %w", err)
			}
			hd(2, 4)
			return n.page.WaitLoad()
		}
	}
	return fmt.Errorf("MECID %s not found in search results", mecid)
}

func (n *Navigator) OpenReportsTab() error {
	link, err := n.page.ElementR("a", `^Reports$`)
	if err != nil {
		return fmt.Errorf("find Reports link: %w", err)
	}
	if err := link.Click("left", 1); err != nil {
		return fmt.Errorf("click Reports: %w", err)
	}
	hd(3, 5)
	return n.page.WaitLoad()
}

func (n *Navigator) Years() ([]int, error) {
	labels, err := n.page.Elements(`#ContentPlaceHolder_ContentPlaceHolder1_grvReportOutside span[id*='lblYear']`)
	if err != nil {
		return nil, fmt.Errorf("find year labels: %w", err)
	}
	yearRE := regexp.MustCompile(`(20\d{2})`)
	seen := make(map[int]bool)
	var years []int
	for _, l := range labels {
		txt, err := l.Text()
		if err != nil {
			continue
		}
		for _, m := range yearRE.FindAllString(txt, -1) {
			y := atoiSafe(m)
			if y != 0 && !seen[y] {
				seen[y] = true
				years = append(years, y)
			}
		}
	}
	for i := 0; i < len(years); i++ {
		for j := i + 1; j < len(years); j++ {
			if years[i] < years[j] {
				years[i], years[j] = years[j], years[i]
			}
		}
	}
	return years, nil
}

func (n *Navigator) ExpandYear(year int) error {
	yearStr := fmt.Sprintf("%d", year)
	labels, err := n.page.Elements(`#ContentPlaceHolder_ContentPlaceHolder1_grvReportOutside span[id*='lblYear']`)
	if err != nil {
		return fmt.Errorf("find labels: %w", err)
	}
	idx := -1
	for i, l := range labels {
		txt, _ := l.Text()
		if strings.Contains(txt, yearStr) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("year %d not found", year)
	}
	btns, err := n.page.Elements(`#ContentPlaceHolder_ContentPlaceHolder1_grvReportOutside input[id*='ImgRptRight']`)
	if err != nil {
		return fmt.Errorf("find expand buttons: %w", err)
	}
	if idx >= len(btns) {
		return fmt.Errorf("expand button index %d out of range (have %d)", idx, len(btns))
	}
	if err := btns[idx].Click("left", 1); err != nil {
		return fmt.Errorf("click expand: %w", err)
	}
	hd(4, 6)
	return n.page.WaitLoad()
}

func (n *Navigator) ReportIDs() ([]string, error) {
	links, err := n.page.Elements("a")
	if err != nil {
		return nil, fmt.Errorf("find links: %w", err)
	}
	digitRE := regexp.MustCompile(`^\d{5,}$`)
	seen := make(map[string]bool)
	var ids []string
	for _, l := range links {
		txt, err := l.Text()
		if err != nil {
			continue
		}
		t := strings.TrimSpace(txt)
		if !digitRE.MatchString(t) || seen[t] {
			continue
		}
		visible, _ := l.Visible()
		if !visible {
			continue
		}
		seen[t] = true
		ids = append(ids, t)
	}
	return ids, nil
}

// ClickReportLink clicks the link whose visible text equals rid and returns the popup page.
func (n *Navigator) ClickReportLink(rid string) (*rod.Page, error) {
	links, err := n.page.Elements("a")
	if err != nil {
		return nil, fmt.Errorf("find links: %w", err)
	}
	var target *rod.Element
	for _, l := range links {
		txt, _ := l.Text()
		if strings.TrimSpace(txt) == rid {
			vis, _ := l.Visible()
			if vis {
				target = l
				break
			}
		}
	}
	if target == nil {
		return nil, fmt.Errorf("link %s not visible", rid)
	}
	wait := n.page.WaitOpen()
	if err := target.Click("left", 1); err != nil {
		return nil, fmt.Errorf("click link %s: %w", rid, err)
	}
	popup, err := wait()
	if err != nil {
		return nil, fmt.Errorf("wait popup: %w", err)
	}
	return popup, nil
}
