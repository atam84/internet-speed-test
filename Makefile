VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
DIST    := dist
GO      := go
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build build-cli build-gui build-widget package clean help install

# ── Default ──────────────────────────────────────────────────────────────────
all: build

# ── Build ─────────────────────────────────────────────────────────────────────
build:
	@bash scripts/build.sh $(VERSION)

## Build only the CLI binary for all platforms (no CGO, fast)
build-cli:
	@mkdir -p $(DIST)/cli
	@for target in \
	    "linux/amd64" "linux/arm64" \
	    "darwin/amd64" "darwin/arm64" \
	    "windows/amd64"; do \
	    os=$$(echo $$target | cut -d/ -f1); \
	    arch=$$(echo $$target | cut -d/ -f2); \
	    out="$(DIST)/cli/speedtest-$${os}-$${arch}"; \
	    [ "$$os" = "windows" ] && out="$${out}.exe"; \
	    echo "  $$os/$$arch → $$(basename $$out)"; \
	    GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 $(GO) build -trimpath \
	        -ldflags="$(LDFLAGS)" -o "$$out" ./cmd/speedtest/; \
	done

## Build GUI + Widget for current platform only (no Docker needed)
build-gui:
	@mkdir -p $(DIST)/gui $(DIST)/widget
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/gui/speedtest-gui     ./cmd/speedtest-gui/
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/widget/speedtest-widget ./cmd/speedtest-widget/

## Build all three for current platform (quick dev build)
build-native:
	@mkdir -p $(DIST)/cli $(DIST)/gui $(DIST)/widget
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/cli/speedtest       ./cmd/speedtest/
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/gui/speedtest-gui   ./cmd/speedtest-gui/
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/widget/speedtest-widget ./cmd/speedtest-widget/

# ── Quick local install (current platform) ───────────────────────────────────
install: build-native
	install -m755 $(DIST)/cli/speedtest          $(DESTDIR)/usr/local/bin/speedtest
	install -m755 $(DIST)/gui/speedtest-gui      $(DESTDIR)/usr/local/bin/speedtest-gui
	install -m755 $(DIST)/widget/speedtest-widget $(DESTDIR)/usr/local/bin/speedtest-widget
	@echo "Installed to /usr/local/bin/"

# ── Package ───────────────────────────────────────────────────────────────────
package:
	@bash scripts/package.sh $(VERSION)

## Build then package in one shot
release: build package
	@echo ""
	@echo "Release $(VERSION) ready in $(DIST)/packages/"

# ── Dev helpers ───────────────────────────────────────────────────────────────
run-cli:
	$(GO) run ./cmd/speedtest/ $(ARGS)

run-gui:
	$(GO) run ./cmd/speedtest-gui/

run-widget:
	$(GO) run ./cmd/speedtest-widget/

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

tidy:
	$(GO) mod tidy

# ── Clean ─────────────────────────────────────────────────────────────────────
clean:
	rm -rf $(DIST) fyne-cross

# ── Help ──────────────────────────────────────────────────────────────────────
help:
	@echo "Internet Speed Test — build targets"
	@echo ""
	@echo "  make build          Cross-compile all binaries (CLI pure-Go + GUI via fyne-cross)"
	@echo "  make build-cli      CLI only, all platforms (no Docker)"
	@echo "  make build-gui      GUI + Widget, current platform only"
	@echo "  make build-native   All three, current platform (fastest)"
	@echo "  make install        Install to /usr/local/bin (current platform)"
	@echo ""
	@echo "  make package        Create .deb/.rpm/.dmg/.pkg/.exe/.zip packages"
	@echo "  make release        build + package in one shot"
	@echo ""
	@echo "  make run-cli ARGS='--text'"
	@echo "  make run-gui"
	@echo "  make run-widget"
	@echo ""
	@echo "  make clean          Remove dist/ and fyne-cross/"
	@echo "  make tidy           go mod tidy"
	@echo ""
	@echo "  VERSION=$(VERSION)"
