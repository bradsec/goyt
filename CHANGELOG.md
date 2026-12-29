# Changelog

All notable changes to this project are documented here. Releases use calendar
versioning (CalVer): `YYYY.MM.DD`.

## [Unreleased]

### Added

- Releases include `SHA256SUMS` and signed build attestations.

## [2026.12.29]

### Changed

- The startup banner, web header and login page show the same TermBlock name in a blend of blues above a download progress bar. The web UI also uses TermBlock for Intake, Ledger and Settings.
- The startup banner omits colour codes when output is not a terminal.

## [2026.12.22.4]

### Fixed

- Media URLs without a scheme work, and the web UI shows server validation errors.

## [2026.12.22.3]

### Fixed

- Hardware encoding works with VAAPI, on whichever GPU supports it. Every VAAPI convert failed before.
- NVIDIA and Quick Sync converts use a proper quality setting instead of ffmpeg's low default bitrate.
- Hardware encoding is used only after a test encode succeeds; otherwise Convert uses software instead of failing.

## [2026.12.22.2]

### Fixed

- AAC and OGG audio downloads work. AAC is saved as `.m4a`, and OGG holds Vorbis audio.

## [2026.12.22.1]

### Security

- A malicious playlist entry can no longer pass options to yt-dlp, and entries pointing at local or metadata addresses are skipped.
- Saving settings sets the config file's owner through the open file, closing a symlink race when run as root.

## [2026.12.22]

### Fixed

- Convert no longer overwrites an unrelated MP4 that shares the video's name; the converted file is numbered instead.
- Removing a video while it was converting could crash the server.
- Converted videos show their new file size, and the final conversion pass shows "Finalizing file" as intended.
- Delete reports a failure and keeps the entry when a file cannot be deleted, instead of dropping it from the list.
- A download fails with a clear message when yt-dlp finishes without producing the file, instead of showing as completed.
- Cancel, pause, and shutdown take effect while video details are still loading, and a late status update no longer undoes them.
- Turning on automatic cleanup in settings works without a restart.
- A damaged saved queue no longer stops goyt from starting or gets overwritten; it is kept as `.goyt_state.json.invalid`.
- Saving settings can no longer leave a truncated `config.json` when the disk is full, and simultaneous settings and cookies changes no longer overwrite each other.
- A slow older refresh no longer brings back a removed download or outdated progress.

### Security

- The metadata-address check also blocks the IPv4-mapped IPv6 form (`::ffff:169.254.169.254`).

### Changed

- Updated Go to 1.27.5, the Docker image to Alpine 3.25, and the frontend toolchain (TypeScript 7.1, Tailwind CSS 4.3.5, Puppeteer 26).

## [2026.10.30.1]

### Fixed

- Downloads retain their own output file when titles start with http or metadata lookup fails, and dotted title suffixes no longer collapse into one filename.
- Interrupted conversions restore the original file after restart so it can be played, downloaded, or converted again.

## [2026.10.30]

### Fixed

- Whole-playlist downloads no longer drop items once the 100-item queue fills; extra items wait and start as space frees up.
- Whole-playlist downloads skip entries already queued, downloaded, or failed with the same settings, including repeats within the playlist, and report how many were skipped.
- After a restart, interrupted downloads resume in their original order, and more than 100 no longer get marked failed with "Queue full during restoration".

## [2026.10.28.5]

### Fixed

- Convert shows "Starting encoder" with elapsed time until ffmpeg encodes its first frame, instead of a silent bar.
- HDR to SDR conversion scales to the output size before tone mapping, about 3x faster for 4K sources.

## [2026.10.28.4]

### Fixed

- Convert and post-processing ETA now accounts for ffmpeg's speed (a 0.4x encode showed a third of the real time left), and "Processing time" shows elapsed wall-clock time instead of the position in the media. The final faststart pass shows "Finalizing file" instead of sitting at 95%.

## [2026.10.28.3]

### Fixed

- The built-in player no longer autoplays files the browser is likely to mishandle. HDR video, or Dolby/DTS audio the browser cannot decode (Chrome on Linux has no E-AC-3/AC-3 decoder), now shows a notice with Download and Play anyway; Chrome had crashed the tab on 4K HDR + E-AC-3 files.

## [2026.10.28.2]

### Added

- Intake offers **Video range** (SDR or HDR when available) and **Audio quality** (stereo, or surround with 5.1 when available), with saved defaults (`default_video_range`, `default_audio`). Download API requests accept optional `range` and `audio`.
- Saved files carry their measured quality, e.g. `title [4K HDR 5.1 384kbps].mp4`, controlled by the new `quality_in_filename` setting (on by default). Convert updates the suffix.
- Audio-only downloads honour Audio quality: stereo prefers a stereo source, surround keeps 5.1 for M4A (384 kbps AAC), FLAC and WAV. MP3 stays stereo.

### Changed

- The quality label for `best` now reads "Highest available", and Intake labels read Video quality, Video range, Audio quality, Format, in that order. Audio-only downloads show only Audio quality and Format.
- Compatibility mode locks Audio quality only for video downloads.

### Fixed

- Rows of running downloads now update their title and quality badges instead of keeping "Unknown Title".

## [2026.10.28.1]

### Added

- New downloads show selected source quality in a start toast and active-row badges; completed rows use final ffprobe results.
- Completed downloads show final video resolution, HDR, audio channels, and bitrate when available.
- Compatibility mode prefers direct SDR H.264 and stereo AAC downloads at 1080p or lower, then converts when needed. Manual Convert also limits the short side to 1080p and tone maps HDR to SDR. The Intake panel shows the active limit, and converted files get a RE-ENCODED badge.

## [2026.10.28]

### Fixed

- MP4 and WebM downloads now choose the highest available resolution before preferring container-friendly codecs. High-resolution VP9 or AV1 streams are no longer displaced by lower-resolution H.264 or VP9 streams. Downloads still remux by stream copy; optional compatibility re-encoding remains available.
- Paused and canceled downloads remain visible, URL validation ignores stale replies, and connection status recovers after a successful poll.
- State-changing API requests with a cross-origin `Origin` header are rejected via Go's `http.CrossOriginProtection`.
- `/api/login` is limited to 10 attempts per minute per client IP.
- Responses send `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy: same-origin`.
- Titles with a fake extension (for example `Clip./x`) can no longer inject path separators or yt-dlp template fields into the output filename.
- Failed downloads keep yt-dlp's final `ERROR` message instead of sometimes showing only `exit status 1`.
- `goyt setpass` now rotates the session secret, so changing the password signs out existing sessions.
- Go toolchain 1.27.3 fixes 11 reachable standard library vulnerabilities; GitHub Actions and npm tooling updated to current releases.
- Queue workers now claim downloads once, state saves are serialized, and temporary-file cleanup only matches the exact output filename.

## [2026.08.29.5]

### Fixed

- The multi-arch container image failed to publish: `npm ci` in the build stage
  crashed with `SIGILL` on `linux/arm64` under QEMU while running puppeteer's
  postinstall (test-only tooling). The build now runs `npm ci --ignore-scripts`,
  which also speeds it up. This is the first image to actually ship the
  2026.08.29.4 bind-mount permission fix.

## [2026.08.29.4]

### Fixed

- Docker downloads failed with `[Errno 13] Permission denied` when the
  bind-mounted `./downloads` directory was owned by root (Docker auto-creates it
  that way) or by a uid other than the container's runtime user. The image now
  ships an entrypoint that chowns the mounted data directories on start and then
  drops to the unprivileged `goyt` user via `su-exec`, so a plain
  `-v "$(pwd)/downloads:/app/downloads"` works regardless of host ownership.
  Pass `--user` to opt out of the root phase.

## [2026.08.29.3]

### Added

- Releases now publish a pre-built multi-arch container image
  (`linux/amd64`, `linux/arm64`) to `ghcr.io/bradsec/goyt`, tagged with the
  CalVer version and `latest`. `docker-compose.yml` pulls it by default, so a
  Docker install no longer requires a local toolchain build.

### Fixed

- Web UI login was unusable when `WEBUI_PASSWORD` (or a stored password hash)
  was set: the auth middleware redirected `/assets/*` requests to `/login`, so
  the login page received `text/html` for its module script and fonts
  ("Failed to load module script", "invalid sfntVersion"). Static assets under
  `/assets/` are now exempt from the login gate.

## [2026.08.29.2]

### Changed

- Bumped golangci-lint to v2.13.2 so linting runs against the Go 1.27 build
  target; the previous pin could not load the config under Go 1.27.
- Added oxlint for TypeScript and JavaScript linting, wired into CI and
  `npm test`.
- Raised the TypeScript compile target and lib to ES2023.

## [2026.08.29]

### Changed

- Updated the build target to Go 1.27 and refreshed Go and frontend dependencies.
- Migrated browser, service-worker, and UI test sources from JavaScript to
  TypeScript, with compiled assets remaining embedded in the Go binary.
- Updated CI, Docker, Node.js, Alpine, Tailwind CSS, and Puppeteer tooling.
- Migrated golangci-lint to its v2 configuration and enabled modern Go checks.

### Security

- Bounded multipart cookie uploads, hardened session-cookie cleanup, and escaped
  request-derived log values.

### Fixed

- Download-manager configuration updates no longer race active downloads, and
  codec probing no longer holds the manager lock during external I/O.
- Graceful shutdown now cancels and waits for workers, conversions, cleanup,
  progress monitors, and state persistence in the correct order.
- Runtime concurrency changes now resize the conversion limit as well as the
  download worker pool.
- FFmpeg ZIP extraction rejects oversized entries instead of installing a
  silently truncated executable.

## [2026.06.17]

### Fixed

- Large completed files now stream to disk through the browser's native download
  manager instead of being buffered into memory, so the save shows progress and
  no longer appears to hang.
- Download progress bars and spinners no longer reset on each poll; only changed
  cards re-render and the active download patches in place.
- Data race between the API encoding a newly queued download and the worker
  mutating it: the manager now returns a snapshot.
- SaveState no longer holds the state lock across the disk write, so status and
  progress updates are not blocked on the 30s save timer.

## [2026.06.15]

Initial release.
