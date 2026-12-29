# goyt reference

## Command Line Options

```bash
./goyt [options]

Options:
  -port int        Port to run the server on (overrides config file)
  -bind string     Address to bind to, e.g. 0.0.0.0 for all interfaces (overrides config file)
  -config string   Path to configuration file (default "config.json")

Subcommands:
  ./goyt setpass    # set or change the web UI password
  ./goyt clearpass  # remove the web UI password

Examples:
  ./goyt -port 3000              # Run on port 3000
  ./goyt -bind 0.0.0.0           # Expose on all interfaces (LAN access)
  ./goyt -config myconfig.json   # Use custom config file

# Environment Variables
export GOYT_PORT=3000            # Set port via environment
export GOYT_BIND=0.0.0.0         # Set bind address via environment
export WEBUI_PASSWORD=secret     # Enable the login gate without setpass
```

## Configuration

The application creates a `config.json` file on first run with default settings:

```json
{
  "download_path": "./downloads",
  "max_concurrent_downloads": 3,
  "yt_dlp_path": "./assets/yt-dlp/yt-dlp",
  "ffmpeg_path": "ffmpeg",
  "cookies_file_path": "",
  "bind_address": "127.0.0.1",
  "port": 3000,
  "default_video_format": "mp4",
  "default_audio_format": "mp3",
  "default_video_quality": "1080p",
  "default_audio": "stereo",
  "default_video_range": "sdr",
  "quality_in_filename": true,
  "verbose_logging": false,
  "completed_file_expiry_hours": 72,
  "enable_hardware_acceleration": false,
  "optimize_for_low_power": false,
  "reencode_for_compatibility": false,
  "playlist_load_timeout_seconds": 180,
  "download_start_timeout_seconds": 60
}
```

### Configuration Options
- **default_audio**: Default audio quality, `stereo` or `surround` (default `stereo`), for video and audio downloads
- **default_video_range**: Default video range for video downloads, `sdr` or `hdr` (default `sdr`)
- **quality_in_filename**: Append the measured quality to saved filenames after download and after Convert, e.g. `title [4K HDR 5.1 384kbps].mp4` or `song [stereo 245kbps].mp3` (default `true`). The rename never overwrites an existing file
- **download_path**: Directory for downloaded files
- **max_concurrent_downloads**: Number of simultaneous downloads (1-10)
- **yt_dlp_path**: Path to yt-dlp binary (auto-managed)
- **ffmpeg_path**: Path to ffmpeg binary
- **cookies_file_path**: Optional Netscape-format cookies.txt passed to yt-dlp for sites that need a login or block anonymous access. One file holds entries for multiple domains; yt-dlp sends only the cookies matching the URL being downloaded, and the file is applied to both downloads and URL validation. You can set this path (handy for a Docker volume or manual drop-in) or upload a file from **Settings → Cookies file** (Upload / Remove, with a status line). Uploads are written to this path when set, otherwise to `cookies.txt` next to `config.json`. In Docker, set this to a persisted location (for example `/app/downloads/cookies.txt`) so the file survives container recreation
- **bind_address**: Network interface to listen on. Defaults to `127.0.0.1` (loopback only). Set to `0.0.0.0` to allow LAN access; put it behind a reverse proxy with auth/TLS when exposed
- **port**: Web server port
- **verbose_logging**: Enable detailed logging
- **completed_file_expiry_hours**: Auto-cleanup completed downloads after N hours (0 = never)
- **enable_hardware_acceleration**: Use a GPU for Convert and compatibility re-encoding. goyt tries NVIDIA (NVENC), Intel Quick Sync, then VAAPI (Intel/AMD on Linux) with a short test encode and falls back to software when none works; the log names the encoder used. VAAPI needs read/write access to `/dev/dri/renderD*` (usually the `render` group). The Docker image has no GPU drivers, so it encodes in software
- **optimize_for_low_power**: Optimize for battery-powered devices
- **reencode_for_compatibility**: Off by default. When enabled, video prefers a direct SDR H.264 + stereo AAC stream at 1080p or lower, keeping a lower selected quality limit. If unavailable, goyt downloads the best SDR stream near that limit and converts it to H.264 + stereo AAC SDR MP4. The final conversion caps the short side at 1080 pixels, so portrait video stays portrait. This mode overrides a selected non-MP4 container. Audio extraction is unaffected. Without this mode, higher-resolution VP9 and AV1 streams remain available. Completed rows show actual codecs and a **RE-ENCODED** badge when converted. The per-video **Convert** button applies the same 1080p SDR output to an existing file. If another file already has the converted name, goyt numbers the new one, e.g. `title (2).mp4`.
- **playlist_load_timeout_seconds**: Time to wait for a playlist to load (10-1800, default 180). Raise on slow networks or for very large playlists
- **download_start_timeout_seconds**: Time to wait fetching video info before a download starts (10-1800, default 60). Raise on slow networks

Saving settings with a `yt_dlp_path` or `ffmpeg_path` that does not resolve (on
disk or via PATH) is allowed but surfaces a non-blocking warning in the UI.
The `webui_password_hash` and `session_secret` fields are managed by the
`setpass`/`clearpass` subcommands; do not edit them by hand.

## Web UI Password (Optional)

By default the web interface is open with no login required.

### Setting a password

Run the `setpass` subcommand. It prompts for a password with hidden input and stores a PBKDF2 hash (never plaintext) plus a new session secret in `config.json`, which signs out every existing session. Restart goyt for the change to take effect. The hash and secret live in `config.json`, so they persist across rebuilds and restarts.

```bash
./goyt setpass    # set or change the password
./goyt clearpass  # remove the password (re-opens the UI)
```

When a password is set, all pages and API endpoints require a valid session except the login and health endpoints.

### Containers and headless setups

Set the `WEBUI_PASSWORD` environment variable. It overrides the stored hash and enables the login gate without running `setpass`:

```bash
WEBUI_PASSWORD=yourpassword ./goyt
```

### Sessions and TLS

Sessions use an HttpOnly cookie with a 7-day expiry. For remote access, terminate TLS at a reverse proxy so the cookie is transmitted securely.
Login attempts are limited to 10 per minute per client IP. State-changing API requests from another site are rejected using Go's `http.CrossOriginProtection` (`Sec-Fetch-Site`, or `Origin` compared with `Host`). Behind a reverse proxy, forward the original `Host` header. API clients that send neither header remain supported.

## API Endpoints

### Core Operations
- `GET /api/config` - Get current configuration
- `POST /api/config` - Update configuration
- `GET /api/downloads` - List all downloads
- `POST /api/downloads` - Start a new download
- `POST /api/downloads/playlist` - Start playlist download
- `POST /api/downloads/first-video` - Download first video from playlist
- Download request body for these endpoints:
  ```json
  {"url": "https://www.youtube.com/watch?v=...", "type": "video", "quality": "best", "format": "mp4", "audio": "surround", "range": "hdr"}
  ```
  `type` is `video` or `audio`. `quality` is `best` (Highest available), `4k`, `2k`, `1080p`, `720p`, `480p`, `360p` or `worst`; audio downloads ignore it. `format` is `mp4`, `mkv`, `webm` or `avi` for video, and `mp3`, `m4a`, `aac`, `ogg`, `wav` or `flac` for audio. `aac` is saved as `.m4a`, and `ogg` holds Vorbis audio. Optional `audio` is `stereo` (default) or `surround`: surround picks a 5.1 source when one exists and keeps it for MP4, MKV, M4A, FLAC and WAV, while MP3 is always stereo. Optional `range` is `sdr` (default) or `hdr` and applies to video only. Compatibility mode forces stereo SDR for video. Invalid values return `400`
- `POST /api/validate` - Validate URL and detect playlists

### Download Management
- `DELETE /api/downloads/{id}` - Remove a download
- `POST /api/downloads/{id}/cancel` - Cancel active download
- `POST /api/downloads/{id}/pause` - Pause download
- `POST /api/downloads/{id}/resume` - Resume paused download
- `POST /api/downloads/{id}/retry` - Retry failed download
- `POST /api/downloads/{id}/convert` - Convert a completed video to H.264 + AAC MP4
- `GET /api/downloads/{id}/download` - Download completed file
- `GET /api/downloads/{id}/stream` - Stream completed file (in-browser player)

### Bulk Operations
- `POST /api/downloads/clear-queued` - Clear all queued downloads
- `POST /api/downloads/delete-completed` - Delete all completed downloads
- `POST /api/downloads/clear-failed` - Clear all failed downloads

### System
- `GET /api/yt-dlp/version` - Check for yt-dlp updates
- `POST /api/yt-dlp/update` - Update yt-dlp
- `GET /api/versions` - Get current yt-dlp and ffmpeg versions
- `GET /api/ffmpeg/check` - Check whether ffmpeg is available
- `GET /api/cookies` - Show whether a cookies file is present
- `POST /api/cookies` - Upload a cookies file (multipart field `file`)
- `DELETE /api/cookies` - Remove the cookies file
- `POST /api/login`, `POST /api/logout` - Start or end a web UI session
- `GET /health`, `GET /api/health` - Health check with the running version
