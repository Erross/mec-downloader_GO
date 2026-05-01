package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Erross/mec-downloader_GO/internal/mec"
)

const version = "0.1.0"

func main() {
	mecid := flag.String("mecid", "", "MEC committee ID (e.g. C211676)")
	out := flag.String("output", "./PDFs", "Output base directory")
	year := flag.Int("year", 0, "Limit to one year (debug)")
	max := flag.Int("max", 0, "Limit total downloads (debug)")
	headed := flag.Bool("headed", false, "Run with visible Chrome (debug)")
	chromeBin := flag.String("chrome", "", "Override path to Chrome/Edge binary")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("mec-downloader", version)
		return
	}
	if *mecid == "" {
		fmt.Fprintln(os.Stderr, "error: --mecid is required")
		flag.Usage()
		os.Exit(2)
	}

	opts := mec.Options{
		MECID:     *mecid,
		BaseDir:   *out,
		Year:      *year,
		Max:       *max,
		Headed:    *headed,
		ChromeBin: *chromeBin,
	}
	res, err := mec.DownloadCommittee(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Printf("\n%s: %d new, %d skipped, %d failures, %d years\n",
		res.MECID, res.Downloaded, res.Skipped, res.Failures, res.YearsTried)
}
