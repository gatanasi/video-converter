# Video Converter

[![CI](https://github.com/gatanasi/video-converter/actions/workflows/ci.yml/badge.svg)](https://github.com/gatanasi/video-converter/actions/workflows/ci.yml)
[![Smoke Tests](https://github.com/gatanasi/video-converter/actions/workflows/smoke-tests.yml/badge.svg)](https://github.com/gatanasi/video-converter/actions/workflows/smoke-tests.yml)

Convert videos from your device or Google Drive to different formats with a simple web interface.

> 📖 **[User Guide](#)** (you're here) · **[Development Setup](CONTRIBUTING.md)** · **[Docker Reference](DOCKER.md)**

## ✨ Features

- ⬆️ Upload local videos with drag & drop
- 📁 Browse and select videos from Google Drive folders (batch conversion supported)
- 🎬 Convert to MP4 or MOV (H.265) with quality presets
- 🔄 Reverse videos and remove audio
- 📊 Real-time conversion progress tracking, with the option to abort
- 💾 Download, share, and manage converted files in the Library
- 🌙 Dark theme by default, light theme a click away
- 🐳 Ready-to-deploy Docker images

## Convert a video

1. Drop a file onto the source panel or select **Choose video**. The browser previews a frame locally when it can decode the video. You can still convert a file without a preview.
2. Select the large **MOV** or **MP4** label in the output panel to change formats. On phones, the output appears below the source.
3. Choose a quality preset. **Remove sound** is on by default. Turn it off to keep the audio.
4. Select **Convert to MOV** or **Convert to MP4** to start uploading. Track progress below the converter and download the result there, or open **Library** later.

For a batch, select **Google Drive** (the triangular Drive icon on phones), paste a shared folder ID or link, then select **Load videos**. Choose the videos to convert with the same settings. If some requests fail, only those videos stay selected. Check the error and select **Convert** again to retry them. Each video is downloaded from Drive when its conversion starts. If that fails, the error stays below the converter until you dismiss it or reload the page. Select the video again to retry.

The list below the converter shows waiting, running and failed conversions. You can abort a conversion at any time, also while it waits for its turn. This deletes the unfinished video. If the page loses its connection, it catches up when the server is reachable again.

**Reverse video** is for short clips, because all frames have to fit in memory. With the default settings, the limit is about 10 seconds in 1080p and 3 seconds in 4K, at 30 frames per second, and half as much for HDR videos. A longer video fails with a message that says how much memory it would need.

Select **Google Drive** again to return to local uploads. Switching sources clears the current selection.

## Screenshots

<p align="center">
  <a href="docs/screenshots/convert-dark.png"><img width="76%" alt="Desktop view with an MP4 preview beside the MOV output selector and conversion settings below" src="docs/screenshots/convert-dark.png" /></a>
  <a href="docs/screenshots/convert-mobile.png"><img width="22%" alt="Mobile view with the video, output selector and controls stacked vertically" src="docs/screenshots/convert-mobile.png" /></a>
</p>

[Sample frame by Mark Harpur on Unsplash](https://unsplash.com/photos/surfer-sits-on-surfboard-watching-sunset-over-ocean-EGCS-nQPnaA)

## 🚀 Quick Start

### Prerequisites

- Docker and Docker Compose ([install here](https://docs.docker.com/get-docker/))
- Google Drive API key ([get one here](#getting-a-google-drive-api-key))

### Deploy on Your Server

```bash
# 1. Create a directory for the app
mkdir video-converter && cd video-converter

# 2. Download compose.yaml
curl -LO https://github.com/gatanasi/video-converter/releases/latest/download/compose.yaml

# 3. Create .env file with your settings
cat > .env << 'EOF'
GOOGLE_DRIVE_API_KEY=your_api_key_here
ALLOWED_ORIGINS=http://your-server-ip:3000
VERSION=latest
EOF

# Note: ALLOWED_ORIGINS keeps other websites from using your server.
# Set it to the URL where you'll access the web interface.

# 4. Start the application
docker compose up -d

# 5. Access at http://your-server-ip:3000
```

### View Logs

```bash
docker compose logs -f
```

### Stop the Application

```bash
docker compose down
```

### Update to Latest Version

```bash
docker compose pull
docker compose up -d
```

## ⚙️ Configuration

Create a `.env` file with these settings:

### Required

| Variable | Description |
|----------|-------------|
| `GOOGLE_DRIVE_API_KEY` | Your Google Drive API key (see below) |
| `ALLOWED_ORIGINS` | Comma-separated list of the URLs whose pages may use the server (e.g., `https://converter.example.com,https://converter.home.example.com`). The app's own page always may. If this is not set, every website may |

### Optional

| Variable | Default | Description |
|----------|---------|-------------|
| `VERSION` | `latest` | Docker image version (e.g., `1.2.3`) |
| `HOST_PORT` | `3000` | Port to expose on host machine |
| `WORKER_COUNT` | `2` | Number of concurrent conversions. They share the CPU cores, so more of them mainly need more memory |
| `REVERSE_MEMORY_LIMIT_MB` | `1024` | How much memory a video may need while it is reversed. [Longer videos are refused](DOCKER.md#memory-for-reversed-videos) |
| `MAX_FILE_SIZE_MB` | `2000` | Maximum file size in MB. The page refuses larger files before uploading them |
| `DEFAULT_DRIVE_FOLDER_ID` | - | Pre-fill a default Google Drive folder |

### Example .env

```bash
GOOGLE_DRIVE_API_KEY=AIzaSyD...your-key-here
ALLOWED_ORIGINS=https://converter.example.com
VERSION=latest
WORKER_COUNT=2
```

## 🔑 Getting a Google Drive API Key

1. Go to [Google Cloud Console](https://console.cloud.google.com/)
2. Create a new project or select existing one
3. Enable the **Google Drive API**:
   - Go to "APIs & Services" → "Library"
   - Search for "Google Drive API"
   - Click "Enable"
4. Create credentials:
   - Go to "APIs & Services" → "Credentials"
   - Click "Create Credentials" → "API Key"
   - Copy the generated key
5. **(Recommended)** Restrict the API key:
   - Click on the key to edit
   - Under "API restrictions", select "Restrict key"
   - Choose "Google Drive API"
   - Optionally add IP restrictions

## 🌐 Production Deployment

### With HTTPS (Recommended)

For production, use a reverse proxy like nginx or Caddy:

**Example nginx config:**
```nginx
server {
    listen 443 ssl;
    server_name converter.example.com;
    
    ssl_certificate /path/to/cert.pem;
    ssl_certificate_key /path/to/key.pem;

    # nginx refuses uploads above 1 MB by default. The app has its own limit (MAX_FILE_SIZE_MB)
    client_max_body_size 0;

    location / {
        proxy_pass http://localhost:3000;
        proxy_set_header Host $http_host; # As the browser sent it, with the port
        proxy_set_header X-Real-IP $remote_addr;

        # Pass on uploads, downloads and progress updates as they arrive, without storing them
        proxy_http_version 1.1;
        proxy_request_buffering off;
        proxy_buffering off;

        # The longest pause in a transfer, not its whole duration. The app also waits 5 minutes
        client_body_timeout 5m;
        send_timeout 5m;
        proxy_send_timeout 5m;
        proxy_read_timeout 5m;
    }
}
```

The app compares the `Host` header with the address of the page to recognize its own page.

Then update your `.env`:
```bash
ALLOWED_ORIGINS=https://converter.example.com
```

### Specify Version

Instead of `latest`, pin to a specific version:

```bash
VERSION=1.2.3 docker compose up -d
```

View all versions: [Releases](https://github.com/gatanasi/video-converter/releases)

## 🛠️ Advanced Usage

### Using Docker Directly (without compose)

```bash
docker run -d \
  --name video-converter \
  --stop-timeout 30 \
  -p 3000:3000 \
  -e GOOGLE_DRIVE_API_KEY="your_api_key" \
  -e ALLOWED_ORIGINS="http://localhost:3000" \
  -v ./uploads:/app/uploads \
  -v ./converted:/app/converted \
  ghcr.io/gatanasi/video-converter:latest
```

`--stop-timeout 30` gives the server time to stop conversions and clean up; Docker's default is 10 seconds.

## 📚 Additional Documentation

- **[CONTRIBUTING.md](CONTRIBUTING.md)** - Development setup, building from source, submitting PRs
- **[DOCKER.md](DOCKER.md)** - Advanced Docker commands and troubleshooting
- **[tests/README.md](tests/README.md)** - Smoke tests and end-to-end testing
- **[Releases](https://github.com/gatanasi/video-converter/releases)** - Version history and changelogs

## 🧑‍💻 Development Notes

- The repository uses a single workspace-level `pnpm-lock.yaml` in the project root. Always run `pnpm install` from the root directory to keep the shared lockfile authoritative—do not create package-level lockfiles inside `frontend/` or `tests/`.
- Use workspace filters for package-specific scripts, e.g., `pnpm --filter ./frontend run build` or `pnpm --filter smoke-tests test`, so that every command still respects the shared dependency graph.

## 🤝 Contributing

Want to contribute? Check out [CONTRIBUTING.md](CONTRIBUTING.md) for:
- Local development setup
- Building from source
- Testing and code style
- Submitting pull requests

## 📄 License

MIT License - see [LICENSE](LICENSE) file for details.

## 🔗 Links

- **Issues**: [Report bugs or request features](https://github.com/gatanasi/video-converter/issues)
- **Docker Images**: [ghcr.io/gatanasi/video-converter](https://github.com/gatanasi/video-converter/pkgs/container/video-converter)
