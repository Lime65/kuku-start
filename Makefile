BINARY  := bin/kuku
PREFIX  ?= /usr/local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X github.com/Lime65/kuku-start/internal/version.Version=$(VERSION) \
	-X github.com/Lime65/kuku-start/internal/version.Commit=$(COMMIT) \
	-X github.com/Lime65/kuku-start/internal/version.Date=$(DATE)

.PHONY: all build setup test race vet fmt lint check clean install uninstall snapshot

all: build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/kuku

# One-shot install: build, then let the binary set up config, autostart and PATH.
setup: build
	./bin/kuku install

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w $$(git ls-files '*.go')

lint:
	golangci-lint run

check: vet test

# Installs to $(PREFIX)/bin so `kuku` works without a path prefix.
# Use `sudo make install` for /usr/local, or `make install PREFIX=$HOME/.local`.
install: build
	install -d $(PREFIX)/bin
	install -m 0755 $(BINARY) $(PREFIX)/bin/kuku

uninstall:
	rm -f $(PREFIX)/bin/kuku

clean:
	rm -rf bin dist

snapshot:
	goreleaser release --snapshot --clean
