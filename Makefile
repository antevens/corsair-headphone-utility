# Build, check and package corsair-headset.

SHELL := bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := all
.DELETE_ON_ERROR:

BINARY := corsair-headset
RULES := 70-$(BINARY).rules
CMD := ./cmd/$(BINARY)
ARCHES := amd64 arm64
STATICCHECK_VERSION := v0.8.2

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
MAINTAINER ?= $(or $(shell git log -1 --format='%an <%ae>' 2>/dev/null),$(shell git config user.name) <$(shell git config user.email)>)
PREFIX ?= /usr/local
UDEVDIR ?= /etc/udev/rules.d
DESTDIR ?=

LDFLAGS := -s -w -X main.version=$(VERSION)
GO_BUILD := CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)'
DIST_BINARIES := $(foreach arch,$(ARCHES),dist/$(BINARY)-$(VERSION)-linux-$(arch))

export MAINTAINER

.PHONY: all help build test vet fmt fmt-check lint dist deb install clean FORCE

## all: check formatting, vet, lint, test and build
all: fmt-check vet lint test build

## help: list targets
help:
	@sed -n 's/^## //p' $(MAKEFILE_LIST)

## build: build bin/corsair-headset for this machine
build:
	$(GO_BUILD) -o bin/$(BINARY) $(CMD)

## test: run unit tests with the race detector
test:
	go test -race ./...

## vet: run go vet
vet:
	go vet ./...

## fmt: format Go sources
fmt:
	gofmt -w .

## fmt-check: fail if Go sources need formatting
fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [[ -n "$${unformatted}" ]]; then \
	  echo "gofmt needed for:" >&2; \
	  echo "$${unformatted}" >&2; \
	  exit 1; \
	fi

## lint: run staticcheck and shellcheck
lint:
	go run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) ./...
	shellcheck --enable=require-variable-braces packaging/build-deb.sh packaging/debian/postinst packaging/debian/prerm

## dist: build release binaries, udev rules, .deb packages and checksums in dist/
dist: $(DIST_BINARIES) dist/$(RULES) deb
	cd dist && sha256sum -- $(BINARY)* $(RULES) > SHA256SUMS

## deb: build .deb packages in dist/
deb: $(DIST_BINARIES) dist/$(RULES)
	for arch in $(ARCHES); do \
	  packaging/build-deb.sh "dist/$(BINARY)-$(VERSION)-linux-$${arch}" "$${arch}" '$(VERSION)' dist/$(RULES) dist; \
	done

dist/$(BINARY)-$(VERSION)-linux-%: FORCE
	GOOS=linux GOARCH=$* $(GO_BUILD) -o $@ $(CMD)

dist/$(RULES): FORCE
	@mkdir -p dist
	go run $(CMD) udev-rules > $@

## install: install the binary and udev rules (PREFIX, UDEVDIR, DESTDIR)
install: build
	install -D -m 0755 bin/$(BINARY) $(DESTDIR)$(PREFIX)/bin/$(BINARY)
	install -d $(DESTDIR)$(UDEVDIR)
	bin/$(BINARY) udev-rules > $(DESTDIR)$(UDEVDIR)/$(RULES)

## clean: remove build output
clean:
	rm -rf bin dist

FORCE:
