# Internet Speed Test

A comprehensive internet connection diagnostics tool written in Go.  
Three binaries, one module — CLI with a rich TUI, a full desktop GUI, and a compact always-visible widget.

```
⚡ Internet Speed Test
  Comcast  ·  Chicago, US

  Ping         ████████████████████  24.5 ms   ±1.8 ms  0.0% loss
  DNS          ████████████████████  sys 12ms  CF 5ms  G 8ms
  Download     ████████████████████  94.32 Mbps
  Upload       ████████████████████  42.18 Mbps
  Bufferbloat  ████████████████████  +6 ms

  speed  ▄▅▆▇█▇█▇▆█▇█▇█████▇█▇

  Grade  A  Excellent
```

---

## Features

### `speedtest` — Command-line tool

| Mode | Flag | Description |
|------|------|-------------|
| TUI (default in terminal) | `--tui` | Live progress bars, sparkline, grade |
| Plain text | `--text` | Single-pass human-readable output |
| JSON | `--json` | Machine-readable, one object per run |
| Watch | `--watch` | Repeat automatically every N seconds |

**What it measures:**

| Metric | How |
|--------|-----|
| Ping & Jitter | 20 HTTPS round-trips to Cloudflare, stddev = jitter |
| Packet loss | Failed pings out of 20 attempts |
| DNS latency | Parallel lookups via system resolver, 1.1.1.1, and 8.8.8.8 |
| Download | 5 × 5 MB chunks from `speed.cloudflare.com/__down` |
| Upload | 5 × 3 MB chunks via POST to `speed.cloudflare.com/__up` |
| Bufferbloat | Ping measured while a 100 MB background download saturates the link |
| ISP / location | `ip-api.com/json` |
| Grade (A–F) | Worst score across ping / jitter / packet loss / bufferbloat |

**Subcommands:**

`speedtest gaming` — latency-focused test for online gaming

- Stricter grading thresholds (ping A < 30 ms, jitter A < 3 ms)
- Concurrent latency probes to 7 game platforms (Steam, Battle.net, PlayStation, Xbox Live, Epic Games, Riot, EA)
- Bufferbloat under load
- Suitability verdict per game category (Competitive FPS / Casual / MMO / Turn-based)

`speedtest streaming` — download speed mapped to streaming quality

- Download + upload measurement
- Concurrent reachability and latency probes for 7 platforms (Netflix, YouTube, Disney+, Amazon Prime, Apple TV+, Twitch, Spotify)
- Best achievable quality tier per platform (4K Ultra HD → SD)

---

### `speedtest-gui` — Desktop GUI

Full Fyne-based dark-theme GUI with three tabs:

- **Standard** — all metrics, grade, grade explanation
- **Gaming** — ping/jitter/loss/bufferbloat, game server latency table, suitability verdict
- **Streaming** — download speed, per-platform quality assessment

Live progress bar and status line during each test.  
Press **▶ Run** to start; results update in place.

---

### `speedtest-widget` — Desktop widget

Compact 330 × 210 px always-visible window.  
Shows the most recent results at a glance:

```
┌─────────────────────────────────┐
│  ↓  94.3 Mbps    ↑  42.2 Mbps  │
│  Ping  24 ms     Grade  A (Excellent) │
│  Comcast · Chicago, US          │
│  ─────────────────────────────  │
│  [Run Now]   Next: 4:32         │
│  Updated  18:05                 │
└─────────────────────────────────┘
```

- Auto-refreshes every **5 minutes**
- Click **Run Now** to trigger an immediate test
- Countdown to next auto-refresh shown in real time

---

## Project layout

```
cmd-line/
├── Makefile
├── scripts/
│   ├── build.sh          # cross-compile all binaries
│   └── package.sh        # create .deb / .rpm / .dmg / .exe / .zip
├── packaging/
│   └── windows/
│       └── installer.nsi # NSIS Windows installer script
│
├── cmd/
│   ├── speedtest/        # CLI entry point
│   ├── speedtest-gui/    # GUI entry point
│   └── speedtest-widget/ # Widget entry point
│
├── core/                 # shared speedtest engine (package speedtest)
│   ├── speedtest.go      # standard test, grading, DNS, bufferbloat
│   ├── gaming.go         # gaming test
│   └── streaming.go      # streaming test
│
└── internal/ui/          # CLI rendering (TUI, text, JSON)
    ├── tui.go
    ├── text.go
    ├── gaming.go
    └── streaming.go
```

---

## Usage

### CLI

```bash
# Auto-detects terminal: TUI in a terminal, plain text in a pipe
speedtest

# Explicit modes
speedtest --tui          # live TUI
speedtest --text         # plain text
speedtest --json         # JSON to stdout
speedtest --json | jq .  # pipe-friendly

# Watch mode — repeats every 60 s (default)
speedtest --watch
speedtest --watch --interval 300   # every 5 minutes
speedtest --watch --json           # JSON stream

# Subcommands
speedtest gaming
speedtest gaming --text
speedtest gaming --json

speedtest streaming
speedtest streaming --tui
```

**Example JSON output (standard test):**
```json
{
  "timestamp": "2026-04-28T18:05:12Z",
  "ping_ms": 24.5,
  "jitter_ms": 1.8,
  "packet_loss_pct": 0.0,
  "download_mbps": 94.32,
  "upload_mbps": 42.18,
  "bufferbloat_ms": 6,
  "dns": {
    "system_ms": 12,
    "cloudflare_ms": 5,
    "google_ms": 8
  },
  "grade": "A",
  "grade_causes": [
    { "metric": "All metrics", "grade": "A", "reason": "All connection metrics are within excellent range" }
  ],
  "isp": "Comcast",
  "city": "Chicago",
  "country": "US"
}
```

### GUI

```bash
speedtest-gui
```

### Widget

```bash
speedtest-widget
```

The widget auto-runs its first test 500 ms after launch.

---

## Building

### Requirements

| Requirement | Version | Used for |
|-------------|---------|----------|
| **Go** | 1.21 + | All three binaries |
| **GCC / Clang** | any modern | GUI & Widget (CGO for Fyne) |
| **X11 / OpenGL dev headers** | — | GUI & Widget on Linux |
| **Docker** | 20 + | Cross-compilation of GUI/Widget via `fyne-cross` |
| **fyne-cross** | latest | Cross-compilation of GUI/Widget |

**Linux — install build dependencies:**
```bash
sudo apt-get install \
    gcc libgl1-mesa-dev xorg-dev \
    pkg-config
```

**macOS — install build dependencies:**
```bash
# Xcode Command Line Tools (includes clang, OpenGL headers)
xcode-select --install
```

**Windows — install build dependencies:**
```bash
# Install MSYS2 (https://www.msys2.org/), then inside MSYS2:
pacman -S mingw-w64-x86_64-gcc mingw-w64-x86_64-pkg-config
```

**Install fyne-cross (for cross-compilation of GUI/Widget):**
```bash
go install github.com/fyne-io/fyne-cross@latest
# Docker must be running — fyne-cross pulls platform-specific images
```

---

### Quick build (current platform only)

```bash
make build-native
# → dist/cli/speedtest
# → dist/gui/speedtest-gui
# → dist/widget/speedtest-widget
```

### CLI only — all platforms (no Docker, no CGO)

The CLI binary uses pure Go (no CGO), so it cross-compiles without any extra toolchain:

```bash
make build-cli
# → dist/cli/speedtest-linux-amd64
# → dist/cli/speedtest-linux-arm64
# → dist/cli/speedtest-darwin-amd64
# → dist/cli/speedtest-darwin-arm64
# → dist/cli/speedtest-windows-amd64.exe
```

Or manually:
```bash
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -o speedtest-linux-amd64   ./cmd/speedtest/
GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -o speedtest-linux-arm64   ./cmd/speedtest/
GOOS=darwin  GOARCH=amd64 CGO_ENABLED=0 go build -o speedtest-darwin-amd64  ./cmd/speedtest/
GOOS=darwin  GOARCH=arm64 CGO_ENABLED=0 go build -o speedtest-darwin-arm64  ./cmd/speedtest/
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o speedtest-windows-amd64.exe ./cmd/speedtest/
```

### GUI + Widget — all platforms (requires Docker + fyne-cross)

```bash
make build
# → dist/cli/   (5 platforms)
# → dist/gui/   (5 platforms, .app bundle on macOS)
# → dist/widget/ (5 platforms)
```

Or use the build script directly:
```bash
./scripts/build.sh v1.0.0
```

The script automatically falls back to native-only GUI/Widget build if Docker or `fyne-cross` is unavailable.

### All Makefile targets

```
make build          Cross-compile everything (CLI + GUI/Widget via fyne-cross)
make build-cli      CLI only, all platforms — no Docker required
make build-gui      GUI + Widget, current platform only
make build-native   All three, current platform (fastest dev build)
make install        Install to /usr/local/bin (current platform)

make package        Create distribution packages (see below)
make release        build + package in one shot

make run-cli ARGS='--text'
make run-gui
make run-widget

make clean          Remove dist/ and fyne-cross/
make tidy           go mod tidy
make help           Show this list
```

---

## Packaging

Run the packaging script after building:

```bash
make package VERSION=v1.0.0
# or
./scripts/package.sh v1.0.0
```

All packages are written to `dist/packages/` with a `SHA256SUMS` file.

### Output

| Package | Tool required |
|---------|--------------|
| `*.tar.gz` (Linux, macOS) | `tar` — always available |
| `*.zip` (Windows) | `zip` — always available |
| `*.deb` (Debian/Ubuntu amd64 + arm64) | `dpkg-deb` |
| `*.rpm` (RHEL/Fedora amd64 + aarch64) | `fpm` **or** `rpmbuild` |
| `*-setup.exe` (Windows NSIS installer) | `makensis` |
| `*.dmg` (macOS) | `hdiutil` — macOS only |
| `*.pkg` (macOS) | `pkgbuild` — macOS only |

### Install packaging tools

**Linux:**
```bash
# .deb (already available on Debian/Ubuntu)
sudo apt-get install dpkg

# .rpm (pick one)
sudo apt-get install rpm          # rpmbuild via apt
gem install fpm                   # fpm (simpler, multi-format)

# Windows installer
sudo apt-get install nsis         # makensis
```

**macOS:**
```bash
brew install makensis             # Windows installer on macOS
# .dmg and .pkg use built-in hdiutil / pkgbuild — no install needed
gem install fpm                   # optional, for .rpm on macOS
```

### What each package contains

**`.tar.gz` / `.zip`**  
All three binaries (CLI, GUI, Widget) + `README.txt`

**`.deb` / `.rpm`**  
Installs to `/usr/local/bin/`:
- `speedtest`
- `speedtest-gui` (if cross-compiled)
- `speedtest-widget` (if cross-compiled)

**Windows installer (`.exe`)**  
NSIS-based installer with component selection:
- CLI — installs `speedtest.exe` + adds install directory to `%PATH%`
- GUI — installs `speedtest-gui.exe` with Desktop and Start Menu shortcuts
- Widget — installs `speedtest-widget.exe` with a Startup folder shortcut

**macOS `.dmg`**  
Disk image with the GUI `.app` bundle (drag to Applications).

**macOS `.pkg`**  
Installer for CLI tools → `/usr/local/bin/`.

---

## Grade scale

| Grade | Label | Meaning |
|-------|-------|---------|
| A | Excellent | All metrics in top range |
| B | Good | Minor degradation in one metric |
| C | Fair | Noticeable impact on calls or games |
| D | Poor | Significant real-world impact |
| F | Very poor | Barely usable for real-time apps |

Grade is the **worst** individual score across ping, jitter, packet loss, and bufferbloat.  
The output always explains which metric is pulling the grade down and why.

### Standard thresholds

| Metric | A | B | C | D | F |
|--------|---|---|---|---|---|
| Ping | < 20 ms | < 50 ms | < 100 ms | < 200 ms | ≥ 200 ms |
| Jitter | < 5 ms | < 15 ms | < 30 ms | < 50 ms | ≥ 50 ms |
| Packet loss | 0% | < 0.5% | < 2% | < 5% | ≥ 5% |
| Bufferbloat | < 5 ms | < 30 ms | < 60 ms | < 200 ms | ≥ 200 ms |

### Gaming thresholds (stricter)

| Metric | A | B | C | D | F |
|--------|---|---|---|---|---|
| Ping | < 30 ms | < 60 ms | < 100 ms | < 150 ms | ≥ 150 ms |
| Jitter | < 3 ms | < 10 ms | < 25 ms | < 50 ms | ≥ 50 ms |
| Packet loss | 0% | < 0.5% | < 2% | < 5% | ≥ 5% |
| Bufferbloat | < 5 ms | < 20 ms | < 50 ms | < 150 ms | ≥ 150 ms |

---

## Dependencies

| Package | Purpose |
|---------|---------|
| [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | TUI framework |
| [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | TUI styling |
| [spf13/cobra](https://github.com/spf13/cobra) | CLI flags and subcommands |
| [mattn/go-isatty](https://github.com/mattn/go-isatty) | Auto-detect terminal vs pipe |
| [fyne.io/fyne/v2](https://fyne.io) | GUI and Widget |

Test endpoints: `speed.cloudflare.com` (speed), `ip-api.com/json` (ISP/location).

---

## License

MIT
