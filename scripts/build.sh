#!/usr/bin/env bash
# build.sh — cross-compile all three speedtest binaries
#
# Usage:
#   ./scripts/build.sh [version]          # e.g. ./scripts/build.sh v1.2.0
#   ./scripts/build.sh                    # auto-detects version from git tag
#
# Outputs:
#   dist/cli/     — CLI binaries for all platforms (pure Go, no CGO)
#   dist/gui/     — GUI binaries (fyne-cross / Docker required)
#   dist/widget/  — Widget binaries (fyne-cross / Docker required)
#
# Requirements:
#   - Go 1.21+
#   - Docker (for GUI/Widget cross-compilation via fyne-cross)
#   - fyne-cross: go install github.com/fyne-io/fyne-cross@latest
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="${ROOT}/dist"

# ── Version ─────────────────────────────────────────────────────────────────
VERSION="${1:-}"
if [[ -z "$VERSION" ]]; then
    VERSION=$(git -C "$ROOT" describe --tags --always 2>/dev/null || echo "dev")
fi
LDFLAGS="-s -w -X main.version=${VERSION}"
echo "==> Version: ${VERSION}"

# ── Targets ─────────────────────────────────────────────────────────────────
CLI_TARGETS=(
    "linux   amd64"
    "linux   arm64"
    "darwin  amd64"
    "darwin  arm64"
    "windows amd64"
)

# Platforms supported by fyne-cross
GUI_PLATFORMS="linux/amd64,linux/arm64,darwin/amd64,darwin/arm64,windows/amd64"

# ── Helpers ──────────────────────────────────────────────────────────────────
die()  { echo "ERROR: $*" >&2; exit 1; }
info() { echo "    $*"; }

require_go() {
    command -v go >/dev/null || die "go not found in PATH"
    info "Go $(go version | awk '{print $3}')"
}

check_fyne_cross() {
    if command -v fyne-cross >/dev/null 2>&1; then
        echo "yes"
    elif go env GOPATH >/dev/null 2>&1 && [ -x "$(go env GOPATH)/bin/fyne-cross" ]; then
        export PATH="$(go env GOPATH)/bin:$PATH"
        echo "yes"
    else
        echo "no"
    fi
}

# ── Build CLI (pure Go — no CGO needed) ─────────────────────────────────────
build_cli() {
    echo ""
    echo "==> Building CLI (speedtest) for all platforms..."
    mkdir -p "${DIST}/cli"

    for target in "${CLI_TARGETS[@]}"; do
        read -r os arch <<< "$target"
        suffix=""
        [[ "$os" == "windows" ]] && suffix=".exe"
        outname="speedtest-${os}-${arch}${suffix}"

        info "${os}/${arch} → ${outname}"
        GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 \
            go build -C "$ROOT" -trimpath \
            -ldflags="$LDFLAGS" \
            -o "${DIST}/cli/${outname}" \
            ./cmd/speedtest/
    done
    echo "    Done."
}

# ── Build GUI + Widget (Fyne — needs CGO) ───────────────────────────────────
build_gui_widget_native() {
    echo ""
    echo "    Falling back to native-only build (current platform)..."
    mkdir -p "${DIST}/gui" "${DIST}/widget"

    go build -C "$ROOT" -trimpath \
        -ldflags="$LDFLAGS" \
        -o "${DIST}/gui/speedtest-gui" \
        ./cmd/speedtest-gui/

    go build -C "$ROOT" -trimpath \
        -ldflags="$LDFLAGS" \
        -o "${DIST}/widget/speedtest-widget" \
        ./cmd/speedtest-widget/

    info "Native GUI/Widget built in ${DIST}/{gui,widget}/"
}

build_gui_widget_cross() {
    echo ""
    echo "==> Building GUI (speedtest-gui) with fyne-cross..."
    mkdir -p "${DIST}/gui"

    fyne-cross linux  -arch=amd64,arm64 -app-id=com.speedtest.gui \
        -app-version="$VERSION" -output=speedtest-gui \
        -dir "$ROOT" ./cmd/speedtest-gui/

    fyne-cross darwin -arch=amd64,arm64 -app-id=com.speedtest.gui \
        -app-version="$VERSION" -output=speedtest-gui \
        -dir "$ROOT" ./cmd/speedtest-gui/

    fyne-cross windows -arch=amd64 -app-id=com.speedtest.gui \
        -app-version="$VERSION" -output=speedtest-gui \
        -dir "$ROOT" ./cmd/speedtest-gui/

    echo ""
    echo "==> Building Widget (speedtest-widget) with fyne-cross..."
    mkdir -p "${DIST}/widget"

    fyne-cross linux  -arch=amd64,arm64 -app-id=com.speedtest.widget \
        -app-version="$VERSION" -output=speedtest-widget \
        -dir "$ROOT" ./cmd/speedtest-widget/

    fyne-cross darwin -arch=amd64,arm64 -app-id=com.speedtest.widget \
        -app-version="$VERSION" -output=speedtest-widget \
        -dir "$ROOT" ./cmd/speedtest-widget/

    fyne-cross windows -arch=amd64 -app-id=com.speedtest.widget \
        -app-version="$VERSION" -output=speedtest-widget \
        -dir "$ROOT" ./cmd/speedtest-widget/

    # fyne-cross puts output under fyne-cross/bin/ — move to dist/
    if [[ -d "${ROOT}/fyne-cross/bin" ]]; then
        cp -r "${ROOT}/fyne-cross/bin/"* "${DIST}/"
        rm -rf "${ROOT}/fyne-cross"
    fi

    info "Cross-compiled GUI/Widget done."
}

# ── Main ─────────────────────────────────────────────────────────────────────
cd "$ROOT"
require_go

# Always build the CLI (no CGO, pure cross-compilation)
build_cli

# GUI/Widget: use fyne-cross if available, else native fallback
HAS_FC=$(check_fyne_cross)
HAS_DOCKER=$(command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 && echo "yes" || echo "no")

echo ""
echo "==> GUI/Widget build strategy:"
info "fyne-cross: ${HAS_FC}   docker: ${HAS_DOCKER}"

if [[ "$HAS_FC" == "yes" && "$HAS_DOCKER" == "yes" ]]; then
    build_gui_widget_cross
else
    if [[ "$HAS_FC" == "no" ]]; then
        echo "    Install fyne-cross: go install github.com/fyne-io/fyne-cross@latest"
    fi
    if [[ "$HAS_DOCKER" == "no" ]]; then
        echo "    Docker is required for cross-compilation."
    fi
    build_gui_widget_native
fi

# ── Checksums ────────────────────────────────────────────────────────────────
echo ""
echo "==> Generating checksums..."
(cd "${DIST}" && find . -type f ! -name "*.sha256" | sort | \
    xargs sha256sum > SHA256SUMS 2>/dev/null || true)

echo ""
echo "==> Build complete!"
echo "    Output: ${DIST}/"
ls "${DIST}"/cli/ 2>/dev/null | sed 's/^/    /'
