<h1><img src="internal/ui/assets/img/wordmark.svg" alt="goyt" width="238"></h1>

[![Release](https://img.shields.io/github/v/release/bradsec/goyt?label=release)](https://github.com/bradsec/goyt/releases/latest)
[![Tests](https://img.shields.io/github/actions/workflow/status/bradsec/goyt/quality.yml?branch=main&label=tests)](https://github.com/bradsec/goyt/actions/workflows/quality.yml)
[![Build](https://img.shields.io/github/actions/workflow/status/bradsec/goyt/release.yml?label=build)](https://github.com/bradsec/goyt/actions/workflows/release.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/bradsec/goyt)](go.mod)
[![License: MIT](https://img.shields.io/github/license/bradsec/goyt)](LICENSE)
[![Container image](https://img.shields.io/badge/ghcr.io-bradsec%2Fgoyt-blue?logo=docker)](https://github.com/bradsec/goyt/pkgs/container/goyt)

A self-hosted, cross-platform web interface for yt-dlp, written in Go. Download video and audio from any site yt-dlp supports, with ffmpeg handling merging and optional re-encoding.

![goyt web UI](docs/screenshot.png)

## Features

- **Multi-format downloads**: MP4, MKV, WebM, AVI video and MP3, M4A, AAC, OGG, WAV, FLAC audio
- **Download options**: For video, Intake offers **Video quality** (Highest available, 4K, 1440p, 1080p, 720p, 480p, 360p, Smallest size), **Video range** (SDR, or HDR when available), **Audio quality** (Stereo, or Surround with 5.1 when the site offers it) and **Format**. For audio only, it shows **Audio quality** and **Format**. Unavailable choices fall back to stereo SDR. Compatibility mode always uses stereo SDR for video. WebM keeps surround only for Opus tracks, and MP3 is always stereo; use MP4, MKV, M4A, FLAC or WAV for 5.1
- **Fast by default**: Video is remuxed into the chosen container without re-encoding; optional H.264 + AAC transcode for older devices
- **Best available resolution**: MP4 and WebM selection prioritizes resolution, then prefers compatible source codecs at the same resolution. Higher-resolution MP4 downloads can contain VP9 or AV1 video. Enable compatibility mode to prefer direct H.264 + AAC SDR at 1080p or lower, with conversion when needed
- **Terminal-inspired web UI**: Single dark theme, TermBlock banner and headings, JetBrains Mono, responsive and mobile-friendly
- **Concurrent downloads**: Configurable worker pool (1-10) with queue management
- **Live progress**: Real-time download and ffmpeg processing progress per item
- **Media quality**: New downloads show selected source quality in a toast and active rows. Completed rows show final video resolution, HDR, audio channels, and bitrate from the downloaded file when available
- **Queue controls**: Pause, resume, cancel, retry, and bulk clear of queued/completed/failed items
- **Playlist handling**: Automatic playlist detection with whole-playlist or first-video options. Whole playlists skip duplicates and queue every remaining item; interrupted downloads resume in their original order after a restart.
- **In-browser playback**: Stream completed video/audio in a built-in player
- **Duplicate detection**: Skips items already queued or already present on disk, with a clear notice
- **Cookies support**: Optional Netscape cookies.txt for sites needing login (one file, multiple domains)
- **Checksum-verified auto-updates**: yt-dlp is downloaded and updated automatically, with SHA-256 verification before install
- **Optional password gate**: PBKDF2-hashed web UI login with signed session cookies
- **Secure defaults**: Binds to loopback (127.0.0.1) by default; auto-cleanup of old completed files
- **Configurable**: Settings via config file, CLI flags, or environment variables
- **Cross-platform binaries**: Tagged releases build Linux, macOS, and Windows (amd64 + arm64)
- **Tested**: Go unit tests plus a Puppeteer UI test suite

## Requirements

- **ffmpeg**: Installed and on the system PATH (or set `ffmpeg_path`). On
  Windows, if ffmpeg is missing, goyt offers to download a SHA-256-verified
  build from gyan.dev on first run; on other systems it exits and asks you to
  install ffmpeg, then restart.
- **Python 3.9+** (Linux only): the Linux yt-dlp build is the Python zipapp and
  needs Python at runtime. The macOS and Windows builds are standalone and do
  not. The Docker image already includes Python.
- **A JavaScript runtime** (for YouTube): yt-dlp must run JavaScript to solve
  YouTube's nsig challenge. Without one, YouTube returns only image (storyboard)
  formats and downloads fail with "Requested format is not available". Install
  [Deno](https://deno.com/) (used automatically when present) or Node.js 22+
  (goyt enables it with `--js-runtimes node`). Most other sites do not need this.
- **Go 1.27+**: For building from source
- **Node.js 24+**: For compiling TypeScript and CSS assets; it also satisfies
  the YouTube JavaScript-runtime requirement

## Installation

### Option 1: Docker (easiest)
**Before publishing the port**, note that Docker binds to all interfaces and goyt allows access without a password by default. For local access only, replace `-p 3000:3000` with `-p 127.0.0.1:3000:3000`. For remote access, set `WEBUI_PASSWORD` and use a reverse proxy with TLS.

Every release publishes a ready-to-run multi-arch image to GitHub Container
Registry. No toolchain, no build step:
```bash
docker run -d --name goyt \
  -p 3000:3000 \
  -v "$(pwd)/downloads:/app/downloads" \
  -v goyt-ytdlp:/app/assets/yt-dlp \
  ghcr.io/bradsec/goyt:latest
```
Then open `http://localhost:3000`. Downloads land in `./downloads` on the host;
the container fixes that directory's ownership on start. Existing nested
directories must also be writable by the container user. See [Docker](docs/deployment.md#docker)
for Compose, the login gate, and persistence options.

To stop and remove it:
```bash
docker rm -f goyt
```
Add `docker volume rm goyt-ytdlp` to also drop the cached yt-dlp binary. Your
downloaded files stay in `./downloads`.

### Option 2: Pre-built Binaries
Download the latest release for your platform from the [Releases](https://github.com/bradsec/goyt/releases) section and [verify your download](docs/deployment.md#verify-a-download).

### Option 3: Build from Source
```bash
git clone https://github.com/bradsec/goyt.git
cd goyt
npm install && npm run build
./goyt
```

`npm run build` compiles the CSS, copies fonts, and builds the binary with all
assets (HTML, CSS, JS, fonts, icons) embedded, so the resulting `goyt` binary
is self-contained.

## Quick Start

1. The application automatically downloads yt-dlp on first startup (needs internet). If ffmpeg is missing, Windows users are offered an automatic download; other platforms must install ffmpeg manually.
2. Access the web interface at `http://localhost:3000`.
3. Configure settings as needed via the web UI.
4. Paste a video URL into Intake, choose MP4 and start the download. When it finishes, play the video in the browser or find it in `./downloads` with the default settings.

## Usage

**Completed files expire after 72 hours by default.** Set `completed_file_expiry_hours` to `0` to keep them indefinitely. The API can also delete all completed downloads.

- See [command line options and environment variables](docs/reference.md#command-line-options), [configuration and cookies](docs/reference.md#configuration) and [API endpoints](docs/reference.md#api-endpoints).
- Native installations listen on `127.0.0.1` by default. Before allowing remote access, [set a password](docs/reference.md#web-ui-password-optional) and use TLS. Forward the original `Host` header through the proxy.
- `./goyt setpass` signs out all sessions. `./goyt clearpass` reopens access. Restart after either change. Do not edit `webui_password_hash` or `session_secret` by hand.
- Docker starts as root to take ownership of the download and yt-dlp directories, then switches to the goyt user. Persist `config.json` to keep sessions across restarts. `docker compose down -v` also removes the yt-dlp volume.
- See [production deployment](docs/deployment.md) for systemd, nginx, Docker and Compose. If goyt cannot read the queue, it starts fresh and saves the old file as `.goyt_state.json.invalid`. See [troubleshooting](docs/deployment.md#troubleshooting).

## Development

### Project Structure
```
goyt/
├── cmd/goyt/           # Main application entry point and CLI banner
├── frontend/           # TypeScript browser and service-worker sources
├── internal/
│   ├── api/            # HTTP handlers, middleware, and routing
│   ├── config/         # Configuration management
│   ├── core/           # Download engine and yt-dlp integration
│   ├── manager/        # Download queue management
│   ├── ui/             # Web UI templates and embedded assets
│   └── utils/          # Shared utilities
├── tests/              # Test suites
└── scripts/            # Build and deployment scripts
```

### Frontend Assets
The UI uses TypeScript and Tailwind CSS v4. `npm run build-assets` compiles the
TypeScript sources under `frontend/src` and the CSS-first configuration in
`input.css` into `internal/ui/assets`. Static assets are embedded into the Go
binary via `go:embed`, so rebuild the binary after changing frontend sources or
images. `npm run build` runs the asset build before compiling Go.

### Testing

Run the complete test suite:

```bash
# Lint, type-check, run Go tests, then run UI tests (needs a server on localhost:3000)
npm test

# Compile TypeScript and CSS assets
npm run build-assets

# Run only Go tests
go test ./...

# Run only UI tests (requires a server running on localhost:3000)
npm run test-ui
```

The UI test suite uses Puppeteer to check:
- Page loading, the wordmark and the TermBlock heading font
- Form fields and submit-button validation
- Settings panel and its fields
- Download status sections and empty state
- Responsive layout (no horizontal overflow on mobile)
- API connectivity and absence of console errors

### Contributing
1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Run tests: `npm test`
5. Submit a pull request

## Support

If goyt is useful to you, please consider starring the repository to help others discover it.

[![ko-fi](https://ko-fi.com/img/githubbutton_sm.svg)](https://ko-fi.com/C8G129FZKM)

[Report a problem on GitHub](https://github.com/bradsec/goyt/issues).

## Credits and acknowledgements

- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)** by the yt-dlp developers downloads media. The source uses the Unlicense. goyt downloads and updates unmodified [release files](https://github.com/yt-dlp/yt-dlp#license) at runtime. The licenses of individual builds and their bundled components were not verified.
- **[FFmpeg and ffprobe](https://ffmpeg.org/)** by the FFmpeg developers inspect, merge and convert media. The project lists LGPL or GPL depending on the build. The individual build licenses were not verified. Docker includes FFmpeg. Native installations use the system copy or the optional Windows build from [gyan.dev](https://www.gyan.dev/ffmpeg/builds/).
- **[Deno](https://deno.com/)** by the [Deno developers](https://github.com/denoland/deno) (MIT) runs JavaScript for YouTube challenges. Docker includes Deno. Native installations can use Deno or **[Node.js](https://github.com/nodejs/node/blob/main/LICENSE)** 22+ by the Node.js contributors (MIT).
- **[Python](https://docs.python.org/3/license.html)** by the Python Software Foundation and contributors (PSF License) runs the Linux yt-dlp zipapp.
- **TermBlock** by BRADSEC ([SIL OFL 1.1](internal/ui/assets/fonts/termblock-OFL.txt)) provides the banner and web headings. Its capitals follow Aardvark, a freeware TheDraw font with no named author.
- **[JetBrains Mono](https://www.jetbrains.com/lp/mono/)** by the [JetBrains Mono Project Authors](https://github.com/JetBrains/JetBrainsMono) (SIL Open Font License 1.1) provides the UI typeface.
- **[Tailwind CSS](https://tailwindcss.com/)** by Tailwind Labs (MIT) styles the UI.
- The inline SVG icons resemble **[Lucide](https://github.com/lucide-icons/lucide/blob/main/LICENSE)** by the Lucide contributors (ISC) and **[Feather](https://github.com/feathericons/feather)** by Cole Bemis (MIT). The exact source of each icon was not recorded.
- **[Go](https://go.dev/)** and **[golang.org/x/term](https://github.com/golang/term)** by the Go Authors (BSD-3-Clause) provide the language, standard library, terminal detection and hidden password input.
- **[su-exec](https://github.com/ncopa/su-exec)** by ncopa (MIT) switches the Docker process to the goyt user.

Each dependency is the property of its respective authors and remains under its
own license. The UI design is original to this project.

## License

This project is available under the [MIT License](LICENSE).

The goyt executable invokes yt-dlp and FFmpeg as separate programs and embeds neither.
