# mec-downloader

Headless command-line downloader for Missouri Ethics Commission campaign finance reports.

A Go rewrite of [MO_ethics_Full](https://github.com/Erross/MO_ethics_Full)'s Selenium downloader. Single-binary, runs headless, no GUI dependency, ~15 MB on every platform.

## Why a rewrite?

The original Python+Selenium downloader works but ships with constraints that limit how it can be used:

- Requires a visible Chrome window because it uses `pyautogui` to handle the PDF save dialog. Means it can't run while the user is using their computer, can't run on a server, can't run overnight unattended.
- ~150 MB packaged with PyInstaller (Python runtime + Selenium + Chromium).
- Slow startup due to Python interpreter cold start.
- Single-MECID per invocation — to run a batch you launch N Chrome instances.

This rewrite addresses each of those:

- **Direct HTTP fetch of the Generator URL** instead of save dialog. MEC's `Generator.aspx?Keys=<encrypted>` URL serves the PDF body once generation completes; no save dialog needed.
- **Headless by default** — `--headed` flag for debugging.
- **System Chrome detection** — uses your installed Chrome instead of bundling Chromium. Binary stays ~15 MB.
- **Single static binary** — `mec-downloader.exe` on Windows, just `mec-downloader` on Mac/Linux. No Python install required.
- **Batch mode** — `--mecid-list ids.txt` runs many committees in one browser session.

## Status

v0.1 — single-MECID download path working. Validated against `C000330` (Kansas City Realtors RPAC).

Roadmap:
- [x] Single-MECID download
- [x] Year discovery
- [x] Generator URL fetch + retry
- [ ] Batch mode (`--mecid-list`)
- [ ] Resumable runs (skip already-downloaded reports)
- [ ] Donor/expense extraction (port from `MO_ethics_Full`)
- [ ] Code-signed releases via GitHub Actions
- [ ] Auto-update

## Usage

```bash
mec-downloader --mecid C000330
mec-downloader --mecid C000330 --year 2026 --max 4    # debug: limit to one year, 4 reports
mec-downloader --mecid C000330 --output ./pdfs --headed
```

Output structure:

```
./PDFs/
└── C000330/
    ├── C000330_2026_Step8_273425.pdf
    ├── C000330_2026_Step8_269851.pdf
    └── ...
```

## Build

```bash
go build ./cmd/mec-downloader
```

Cross-compile:

```bash
GOOS=windows GOARCH=amd64 go build -o dist/mec-downloader.exe ./cmd/mec-downloader
GOOS=darwin GOARCH=arm64 go build -o dist/mec-downloader-mac-arm ./cmd/mec-downloader
GOOS=linux GOARCH=amd64 go build -o dist/mec-downloader-linux ./cmd/mec-downloader
```

## Requirements

- Google Chrome or Microsoft Edge installed (auto-detected)
- Network access to `mec.mo.gov`

## License

MIT (or whichever the parent project uses — TBD)
