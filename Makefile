GO      ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PREFIX  ?= $(HOME)/.local
LDFLAGS := -s -w -X zerotex/internal/cli.Version=$(VERSION)

.PHONY: all build install test dist clean

all: build

build:
	@mkdir -p bin
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o bin/zerotex .

install: build
	@mkdir -p $(PREFIX)/bin
	install -m 755 bin/zerotex $(PREFIX)/bin/zerotex
	@echo "Installed to $(PREFIX)/bin/zerotex"

test:
	$(GO) vet ./...
	$(GO) test -v ./...

dist: test
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/zerotex-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/zerotex-linux-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/zerotex-windows-amd64.exe .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/zerotex-darwin-amd64 .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/zerotex-darwin-arm64 .
	cd dist && sha256sum * > checksums.txt

clean:
	rm -rf bin dist
