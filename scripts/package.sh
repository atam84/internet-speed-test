#!/usr/bin/env bash
# package.sh — create distribution packages from pre-built binaries
#
# Usage:
#   ./scripts/package.sh [version]          # uses dist/ binaries
#   ./scripts/package.sh v1.2.0
#
# Creates (when tools are available):
#   dist/packages/
#     speedtest-<ver>-linux-amd64.tar.gz
#     speedtest-<ver>-linux-arm64.tar.gz
#     speedtest-<ver>-linux-amd64.deb
#     speedtest-<ver>-linux-arm64.deb
#     speedtest-<ver>-linux-amd64.rpm
#     speedtest-<ver>-linux-arm64.rpm
#     speedtest-<ver>-darwin-amd64.tar.gz
#     speedtest-<ver>-darwin-arm64.tar.gz
#     speedtest-<ver>-darwin-amd64.dmg      (macOS only)
#     speedtest-<ver>-windows-amd64.zip
#     speedtest-<ver>-windows-amd64-setup.exe  (needs makensis)
#
# Required tools (installed as needed):
#   Linux packages: dpkg-deb (deb) / rpmbuild or fpm (rpm)
#   Windows installer: makensis (NSIS)
#   macOS DMG: hdiutil (built-in on macOS)
#   All platforms: zip, tar (standard)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="${ROOT}/dist"
PKG="${DIST}/packages"
PACKAGING="${ROOT}/packaging"

# ── Version ──────────────────────────────────────────────────────────────────
VERSION="${1:-}"
if [[ -z "$VERSION" ]]; then
    VERSION=$(git -C "$ROOT" describe --tags --always 2>/dev/null || echo "dev")
fi
# Strip leading 'v' for package version fields (deb/rpm require numeric)
PKG_VERSION="${VERSION#v}"
echo "==> Packaging version: ${VERSION} (${PKG_VERSION})"

mkdir -p "$PKG"

# ── Helpers ──────────────────────────────────────────────────────────────────
die()     { echo "ERROR: $*" >&2; exit 1; }
info()    { echo "    $*"; }
skip()    { echo "    [skip] $*"; }
section() { echo ""; echo "==> $*"; }
has()     { command -v "$1" >/dev/null 2>&1; }

bin_cli()    { echo "${DIST}/cli/speedtest-${1}"; }
bin_gui()    { echo "${DIST}/gui/speedtest-gui-${1}"; }       # fyne-cross layout
bin_widget() { echo "${DIST}/widget/speedtest-widget-${1}"; } # fyne-cross layout

# ── 1. TAR.GZ archives (all platforms) ───────────────────────────────────────
pack_targz() {
    local os="$1" arch="$2"
    local plat="${os}-${arch}"
    local name="speedtest-${VERSION}-${plat}"
    local tmp="${PKG}/.tmp-${name}"
    local cli_bin; cli_bin="$(bin_cli "${plat}")"
    [[ "$os" == "windows" ]] && cli_bin="${cli_bin}.exe"

    [[ -f "$cli_bin" ]] || { skip "tar.gz ${plat}: CLI binary not found"; return; }

    info "tar.gz  ${plat}"
    rm -rf "$tmp"
    mkdir -p "$tmp"

    # CLI always present
    cp "$cli_bin" "$tmp/"
    [[ "$os" != "windows" ]] && chmod +x "$tmp/speedtest-${os}-${arch}"

    # GUI / Widget (optional — may not exist if native-only build)
    local gui_bin; gui_bin="$(bin_gui "${plat}")"
    [[ "$os" == "windows" ]] && gui_bin="${gui_bin}.exe"
    [[ -f "$gui_bin" ]] && cp "$gui_bin" "$tmp/"

    local widget_bin; widget_bin="$(bin_widget "${plat}")"
    [[ "$os" == "windows" ]] && widget_bin="${widget_bin}.exe"
    [[ -f "$widget_bin" ]] && cp "$widget_bin" "$tmp/"

    # README snippet
    cat > "$tmp/README.txt" <<EOF
Internet Speed Test ${VERSION}

Binaries:
  speedtest         — CLI (--text / --tui / --json / --watch; gaming & streaming subcommands)
  speedtest-gui     — Desktop GUI (Standard / Gaming / Streaming tabs)
  speedtest-widget  — Compact desktop widget (auto-refreshes every 5 min)

Usage:
  speedtest [--text|--tui|--json] [--watch] [--interval N]
  speedtest gaming
  speedtest streaming
EOF

    if [[ "$os" == "windows" ]]; then
        (cd "$PKG" && zip -qr "${name}.zip" ".tmp-${name}/.") || true
    else
        tar -czf "${PKG}/${name}.tar.gz" -C "${PKG}/.tmp-${name}" .
    fi
    rm -rf "$tmp"
}

section "Creating archives..."
pack_targz linux   amd64
pack_targz linux   arm64
pack_targz darwin  amd64
pack_targz darwin  arm64
pack_targz windows amd64

# ── 2. .deb packages (Linux) ─────────────────────────────────────────────────
pack_deb() {
    local arch="$1" deb_arch="$2"  # deb_arch: amd64, arm64
    local plat="linux-${arch}"
    local cli_bin; cli_bin="$(bin_cli "$plat")"
    [[ -f "$cli_bin" ]] || { skip "deb ${deb_arch}: CLI binary not found"; return; }

    local pkg_name="speedtest-cli_${PKG_VERSION}_${deb_arch}"
    local tmp="${PKG}/.tmp-deb-${deb_arch}"
    info "deb     ${deb_arch}"

    rm -rf "$tmp"
    mkdir -p "${tmp}/DEBIAN"
    mkdir -p "${tmp}/usr/local/bin"
    mkdir -p "${tmp}/usr/share/doc/speedtest-cli"

    # Install binary
    cp "$cli_bin" "${tmp}/usr/local/bin/speedtest"
    chmod 755 "${tmp}/usr/local/bin/speedtest"

    # GUI/Widget
    local gui_bin; gui_bin="$(bin_gui "$plat")"
    if [[ -f "$gui_bin" ]]; then
        cp "$gui_bin" "${tmp}/usr/local/bin/speedtest-gui"
        chmod 755 "${tmp}/usr/local/bin/speedtest-gui"
    fi
    local widget_bin; widget_bin="$(bin_widget "$plat")"
    if [[ -f "$widget_bin" ]]; then
        cp "$widget_bin" "${tmp}/usr/local/bin/speedtest-widget"
        chmod 755 "${tmp}/usr/local/bin/speedtest-widget"
    fi

    # Control file
    cat > "${tmp}/DEBIAN/control" <<EOF
Package: speedtest-cli
Version: ${PKG_VERSION}
Section: net
Priority: optional
Architecture: ${deb_arch}
Maintainer: speedtest <speedtest@example.com>
Description: Internet speed test tool
 Tests download speed, upload speed, ping, jitter, packet loss,
 bufferbloat, and DNS performance. Includes CLI, desktop GUI,
 and a compact desktop widget.
Homepage: https://github.com/example/speedtest
EOF

    # Changelog (minimal)
    cat > "${tmp}/usr/share/doc/speedtest-cli/changelog.Debian.gz" <<'EOF' || true
EOF
    echo "speedtest-cli (${PKG_VERSION}) unstable; urgency=low

  * Release ${PKG_VERSION}

 -- speedtest <speedtest@example.com>  $(date -R)" \
  | gzip -9 > "${tmp}/usr/share/doc/speedtest-cli/changelog.Debian.gz"

    dpkg-deb --build --root-owner-group "$tmp" \
        "${PKG}/${pkg_name}.deb" >/dev/null
    rm -rf "$tmp"
}

section "Creating .deb packages..."
if has dpkg-deb; then
    pack_deb amd64 amd64
    pack_deb arm64 arm64
else
    skip ".deb: dpkg-deb not found (install with: apt-get install dpkg)"
fi

# ── 3. .rpm packages (Linux) ─────────────────────────────────────────────────
pack_rpm() {
    local arch="$1" rpm_arch="$2"  # rpm_arch: x86_64, aarch64
    local plat="linux-${arch}"
    local cli_bin; cli_bin="$(bin_cli "$plat")"
    [[ -f "$cli_bin" ]] || { skip "rpm ${rpm_arch}: CLI binary not found"; return; }

    if has fpm; then
        info "rpm     ${rpm_arch} (via fpm)"
        local files=("${cli_bin}=/usr/local/bin/speedtest")
        local gui_bin; gui_bin="$(bin_gui "$plat")"
        [[ -f "$gui_bin" ]] && files+=("${gui_bin}=/usr/local/bin/speedtest-gui")
        local widget_bin; widget_bin="$(bin_widget "$plat")"
        [[ -f "$widget_bin" ]] && files+=("${widget_bin}=/usr/local/bin/speedtest-widget")

        fpm -s dir -t rpm \
            --name speedtest-cli \
            --version "$PKG_VERSION" \
            --architecture "$rpm_arch" \
            --description "Internet speed test tool — CLI, GUI, Widget" \
            --url "https://github.com/example/speedtest" \
            --maintainer "speedtest <speedtest@example.com>" \
            --license MIT \
            --package "${PKG}/speedtest-cli-${PKG_VERSION}-1.${rpm_arch}.rpm" \
            "${files[@]}"

    elif has rpmbuild; then
        info "rpm     ${rpm_arch} (via rpmbuild)"
        local rpmbuild_root="${PKG}/.rpmbuild-${rpm_arch}"
        mkdir -p "${rpmbuild_root}"/{BUILD,RPMS,SOURCES,SPECS,SRPMS}
        mkdir -p "${rpmbuild_root}/BUILDROOT/speedtest-cli-${PKG_VERSION}-1.${rpm_arch}/usr/local/bin"

        cp "$cli_bin" "${rpmbuild_root}/BUILDROOT/speedtest-cli-${PKG_VERSION}-1.${rpm_arch}/usr/local/bin/speedtest"
        chmod 755 "${rpmbuild_root}/BUILDROOT/speedtest-cli-${PKG_VERSION}-1.${rpm_arch}/usr/local/bin/speedtest"

        cat > "${rpmbuild_root}/SPECS/speedtest-cli.spec" <<EOF
Name:           speedtest-cli
Version:        ${PKG_VERSION}
Release:        1
Summary:        Internet speed test tool
License:        MIT
BuildArch:      ${rpm_arch}

%description
Tests download/upload speed, ping, jitter, packet loss,
bufferbloat, and DNS performance.

%files
/usr/local/bin/speedtest

%changelog
* $(date '+%a %b %d %Y') speedtest <speedtest@example.com> - ${PKG_VERSION}-1
- Release ${PKG_VERSION}
EOF
        rpmbuild --define "_topdir ${rpmbuild_root}" \
                 --define "%buildroot ${rpmbuild_root}/BUILDROOT/speedtest-cli-${PKG_VERSION}-1.${rpm_arch}" \
                 -bb "${rpmbuild_root}/SPECS/speedtest-cli.spec" 2>/dev/null

        find "${rpmbuild_root}/RPMS" -name "*.rpm" -exec cp {} "${PKG}/" \;
        rm -rf "$rpmbuild_root"
    else
        skip "rpm ${rpm_arch}: install 'fpm' or 'rpmbuild'"
        info "  fpm:      gem install fpm"
        info "  rpmbuild: apt-get install rpm  OR  dnf install rpm-build"
    fi
}

section "Creating .rpm packages..."
pack_rpm amd64 x86_64
pack_rpm arm64 aarch64

# ── 4. macOS .dmg ─────────────────────────────────────────────────────────────
pack_dmg() {
    local arch="$1"
    local plat="darwin-${arch}"

    # fyne-cross produces .app bundles; fall back to bare binary in a folder
    local app_src="${DIST}/gui/darwin-${arch}/speedtest-gui.app"
    local bin_src; bin_src="$(bin_gui "$plat")"
    local dmg_name="speedtest-gui-${VERSION}-darwin-${arch}.dmg"

    if [[ ! -d "$app_src" && ! -f "$bin_src" ]]; then
        skip "dmg ${arch}: GUI binary not found"
        return
    fi

    if ! has hdiutil; then
        skip "dmg ${arch}: hdiutil not found (macOS only)"
        return
    fi

    info "dmg     darwin/${arch}"
    local staging="${PKG}/.dmg-${arch}"
    rm -rf "$staging"
    mkdir -p "$staging"

    if [[ -d "$app_src" ]]; then
        cp -r "$app_src" "$staging/"
        # Symlink to Applications for drag-install
        ln -s /Applications "$staging/Applications"
    else
        cp "$bin_src" "$staging/speedtest-gui"
        chmod +x "$staging/speedtest-gui"
    fi

    hdiutil create \
        -volname "SpeedTest GUI ${VERSION}" \
        -srcfolder "$staging" \
        -ov -format UDZO \
        "${PKG}/${dmg_name}" >/dev/null

    rm -rf "$staging"
}

section "Creating macOS .dmg..."
pack_dmg amd64
pack_dmg arm64

# ── 5. macOS .pkg (CLI tools) ────────────────────────────────────────────────
pack_macos_pkg() {
    local arch="$1"
    local plat="darwin-${arch}"
    local cli_bin; cli_bin="$(bin_cli "$plat")"

    [[ -f "$cli_bin" ]] || { skip "pkg ${arch}: CLI binary not found"; return; }

    if ! has pkgbuild; then
        skip "pkg ${arch}: pkgbuild not found (macOS only)"
        return
    fi

    info "pkg     darwin/${arch}"
    local staging="${PKG}/.pkg-${arch}/usr/local/bin"
    rm -rf "${PKG}/.pkg-${arch}"
    mkdir -p "$staging"
    cp "$cli_bin" "${staging}/speedtest"
    chmod 755 "${staging}/speedtest"

    local gui_bin; gui_bin="$(bin_gui "$plat")"
    [[ -f "$gui_bin" ]] && { cp "$gui_bin" "${staging}/speedtest-gui"; chmod 755 "${staging}/speedtest-gui"; }

    local widget_bin; widget_bin="$(bin_widget "$plat")"
    [[ -f "$widget_bin" ]] && { cp "$widget_bin" "${staging}/speedtest-widget"; chmod 755 "${staging}/speedtest-widget"; }

    pkgbuild \
        --root "${PKG}/.pkg-${arch}" \
        --install-location "/" \
        --identifier "com.speedtest.cli" \
        --version "$PKG_VERSION" \
        "${PKG}/speedtest-${VERSION}-darwin-${arch}.pkg" 2>/dev/null

    rm -rf "${PKG}/.pkg-${arch}"
}

section "Creating macOS .pkg..."
pack_macos_pkg amd64
pack_macos_pkg arm64

# ── 6. Windows installer (.exe via NSIS) ─────────────────────────────────────
section "Creating Windows installer..."
NSIS_SCRIPT="${PACKAGING}/windows/installer.nsi"
CLI_WIN="${DIST}/cli/speedtest-windows-amd64.exe"

if ! has makensis; then
    skip "Windows installer: makensis not found"
    info "  Install: apt-get install nsis    (Linux)"
    info "           brew install makensis   (macOS)"
    info "           https://nsis.sourceforge.io  (Windows)"
elif [[ ! -f "$CLI_WIN" ]]; then
    skip "Windows installer: dist/cli/speedtest-windows-amd64.exe not found"
else
    info "Creating Windows installer with NSIS..."
    BINDIR="${DIST}/cli"
    makensis \
        -DVERSION="$PKG_VERSION" \
        -DBINDIR="$BINDIR" \
        -DOUTFILE="${PKG}/speedtest-${VERSION}-windows-amd64-setup.exe" \
        "$NSIS_SCRIPT" 2>/dev/null
fi

# ── 7. Checksums ─────────────────────────────────────────────────────────────
section "Generating checksums..."
(cd "$PKG" && sha256sum ./*.tar.gz ./*.zip ./*.deb ./*.rpm ./*.dmg ./*.pkg ./*.exe 2>/dev/null \
    | tee SHA256SUMS) || true

# ── Summary ──────────────────────────────────────────────────────────────────
echo ""
echo "==> Packages ready in ${PKG}/"
ls -lh "${PKG}"/ 2>/dev/null | grep -v '^total' | grep -v '\.tmp' | awk '{print "    "$0}'
echo ""
echo "    Missing a package? Install the required tool and re-run."
echo "    deb: dpkg-deb   rpm: fpm OR rpmbuild   win: makensis   dmg/pkg: macOS only"
