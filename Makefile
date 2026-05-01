# mec-downloader build targets

BIN := mec-downloader
PKG := ./cmd/mec-downloader
DIST := ./dist
LDFLAGS := -ldflags="-s -w"

.PHONY: build clean fmt vet test all-platforms

build:
	go build $(LDFLAGS) -o $(BIN) $(PKG)

clean:
	rm -rf $(BIN) $(BIN).exe $(DIST)

fmt:
	go fmt ./...

vet:
	go vet ./...

test:
	go test ./...

all-platforms: clean
	mkdir -p $(DIST)
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o $(DIST)/$(BIN)-windows-amd64.exe $(PKG)
	GOOS=darwin  GOARCH=amd64 go build $(LDFLAGS) -o $(DIST)/$(BIN)-darwin-amd64 $(PKG)
	GOOS=darwin  GOARCH=arm64 go build $(LDFLAGS) -o $(DIST)/$(BIN)-darwin-arm64 $(PKG)
	GOOS=linux   GOARCH=amd64 go build $(LDFLAGS) -o $(DIST)/$(BIN)-linux-amd64 $(PKG)
	@ls -lh $(DIST)
