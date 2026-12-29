# Production Deployment

Before binding to all interfaces, [enable authentication](reference.md#web-ui-password-optional) and configure TLS. Forward the original `Host` header through the proxy.

Recommended baseline: 512MB+ RAM, 1GB+ disk for downloads, `ffmpeg` installed
and on `PATH`, and a reverse proxy for TLS. Tune `max_concurrent_downloads` to
your bandwidth and set `completed_file_expiry_hours` to manage storage.

### Verify a download

For releases after 2026.12.29, download the binary and `SHA256SUMS` from the
same release into one directory. Before running the binary, check its checksum
and verify its signed build attestation. This example uses Linux on amd64.

```bash
sha256sum --check --ignore-missing SHA256SUMS
gh attestation verify goyt-linux-amd64 --repo bradsec/goyt
```

### Quick Production Setup

1. **Build for production:**
   ```bash
   npm run build-production
   ```

2. **Set environment variables:**
   ```bash
   export GOYT_PORT=3000
   export GOYT_BIND=0.0.0.0
   ```

3. **Run with a systemd service:**
   ```bash
   sudo systemctl enable goyt
   sudo systemctl start goyt
   ```

### Systemd Service (Linux)

```ini
[Unit]
Description=goyt video downloader
After=network.target

[Service]
Type=simple
User=goyt
WorkingDirectory=/opt/goyt
ExecStart=/opt/goyt/goyt -config /etc/goyt/config.json
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
```

Save as `/etc/systemd/system/goyt.service`, then `sudo systemctl daemon-reload`.

### Reverse Proxy (nginx)

Terminate TLS at the proxy and forward to goyt (bound to `127.0.0.1`):

```nginx
server {
    listen 80;
    server_name yourdomain.com;

    location / {
        proxy_pass http://localhost:3000;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection 'upgrade';
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache_bypass $http_upgrade;
    }
}
```

Keep `proxy_set_header Host $host`: the cross-origin check compares the browser's `Origin` with `Host`, so a rewritten `Host` makes every UI action fail with 403. Behind a proxy all clients share the proxy's IP, so the 10-per-minute login limit applies to all users together.

### Docker

A multi-stage `Dockerfile` builds the CSS assets and Go binary, then ships a
small Alpine runtime with `ffmpeg`, `python3` (required by the yt-dlp zipapp),
`deno` (JavaScript runtime for YouTube's nsig challenge), and `ca-certificates`.
It binds to `0.0.0.0` so the published port is reachable and includes a
`/health` healthcheck. yt-dlp is downloaded and checksum-verified on first
start.

The entrypoint starts as root only to take ownership of the bind-mounted
`/app/downloads` and `/app/assets/yt-dlp`, then runs the app as the unprivileged
`goyt` user via `su-exec`. This is why `-v "$(pwd)/downloads:/app/downloads"`
works even when the host directory is owned by root or another user. Pass
`--user "$(id -u):$(id -g)"` to skip the root phase and run entirely as your own
uid (you must then ensure the mounted directories are writable by that uid).

Each release publishes a pre-built multi-arch image (`linux/amd64`,
`linux/arm64`) to GitHub Container Registry at
[`ghcr.io/bradsec/goyt`](https://github.com/bradsec/goyt/pkgs/container/goyt),
tagged with the CalVer version and `latest`. Pulling it skips the local
toolchain build.

#### Docker Compose (recommended)
```bash
docker compose up -d
```

`docker-compose.yml` pulls `ghcr.io/bradsec/goyt:latest` by default. To build
from source instead, edit the file per its comments and run
`docker compose up -d --build`.

Then open `http://localhost:3000`. Saved files land in `./downloads` on the
host; the auto-downloaded yt-dlp binary persists in the `ytdlp` volume across
container recreates.

To update to a new release:
```bash
docker compose pull
docker compose up -d
```
Compose pulls the newer `latest` image and recreates the container. Downloads
and the `ytdlp` volume carry over. If the file pins a version tag, bump it
first.

To stop and remove it:
```bash
docker compose down
```
Add `-v` (`docker compose down -v`) to also delete the `ytdlp` volume. Files in
`./downloads` are untouched either way.

#### Password and sessions in Docker

Use the `WEBUI_PASSWORD` environment variable to set the web UI password in a
container: uncomment it in `docker-compose.yml` (or pass `-e WEBUI_PASSWORD=...`
to `docker run`). It enables the login gate without `setpass` and needs no
persisted file.

The `setpass` subcommand is the native (non-container) method; in a container it
requires `docker exec -it` and only persists if `config.json` is bind-mounted.
By default `config.json` is not persisted, so the auto-generated `session_secret`
is regenerated on each restart, which logs users out (they can log back in).
To keep login and sessions stable across restarts, bind-mount the config file:

```yaml
    volumes:
      - ./downloads:/app/downloads
      - ./config.json:/app/config.json
      - ytdlp:/app/assets/yt-dlp
```

#### Plain Docker
```bash
docker run -d --name goyt \
  -p 3000:3000 \
  -v "$(pwd)/downloads:/app/downloads" \
  -v goyt-ytdlp:/app/assets/yt-dlp \
  ghcr.io/bradsec/goyt:latest
```

To build the image locally instead, run `docker build -t goyt .` and use `goyt`
in place of `ghcr.io/bradsec/goyt:latest` above.

To update to a new release, pull and recreate:
```bash
docker pull ghcr.io/bradsec/goyt:latest
docker rm -f goyt
docker run -d --name goyt \
  -p 3000:3000 \
  -v "$(pwd)/downloads:/app/downloads" \
  -v goyt-ytdlp:/app/assets/yt-dlp \
  ghcr.io/bradsec/goyt:latest
```
The `goyt-ytdlp` volume and `./downloads` persist across the recreate.

To stop and remove it, `docker rm -f goyt` (add `docker volume rm goyt-ytdlp` to
drop the cached yt-dlp binary too).

To enable the login gate, also set `-e WEBUI_PASSWORD=yourpass`. To keep
sessions stable across restarts, bind-mount the config file as well with
`-v "$(pwd)/config.json:/app/config.json"`.

### Troubleshooting

- **Port already in use**: change `port` in `config.json`, or use `-port` /
  `GOYT_PORT`.
- **Permission denied**: ensure the binary is executable (`chmod +x goyt`).
- **yt-dlp update fails on startup**: check internet access and that GitHub is
  reachable; the existing binary in `./assets/yt-dlp/` is still used if the
  update cannot be fetched.
- **Downloads fail**: confirm `ffmpeg` is installed and on `PATH`
  (`ffmpeg -version`); failed downloads report yt-dlp's own error text.
- **Queue is empty after an upgrade or crash**: if goyt cannot read its saved
  queue, it starts fresh and keeps the old file as `.goyt_state.json.invalid` in
  the download directory.

Logs go to stdout/stderr; enable `verbose_logging` in `config.json` for detail.
