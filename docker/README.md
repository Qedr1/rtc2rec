# rtc2rec in Docker

Run [rtc2rec](../README.md) on Linux with the configuration, MP4 archive and logs stored on the host. One image supports amd64, 386, arm/v6, arm/v7, arm64 and riscv64.

The final image is based on **scratch**. It contains a static Go binary with embedded time zone data and a CA certificate bundle. It has no shell, package manager or FFmpeg. Use direct RTSP streams with H.264 or H.265 video. Recording, archive previews and playback work without server-side transcoding. The browser must support the video codec.

Use an installation with FFmpeg for stream URLs starting with **ffmpeg:**, transcoding or JPEG snapshots from H.264 and H.265 streams.

## Prepare the host

Build from the repository root. Keep the data directory outside the build context so future builds exclude camera credentials, recordings and logs.

```sh
docker build -f docker/Dockerfile -t rtc2rec:local .
mkdir -p "$HOME/.local/share/rtc2rec" && cd "$HOME/.local/share/rtc2rec" && mkdir -p config archive logs
```

Create **config/go2rtc.yaml**. Replace the sample RTSP URL with your camera’s address. For an existing installation, merge these settings into your configuration.

```yaml
streams:
  front: rtsp://192.0.2.10:554/stream
record:
  root: /archive
log:
  output: file:/logs/rtc2rec.log
  format: text
```

## Start the recorder

Choose one method. Both examples bind the web interface to the host’s loopback address and use **TZ** for local recording times. Change **Europe/Moscow** to your time zone.

### Docker Compose

Save **compose.yaml** alongside the three directories.

```yaml
services:
  rtc2rec:
    image: rtc2rec:local
    restart: unless-stopped
    ports:
      - "127.0.0.1:1984:1984"
    environment:
      TZ: Europe/Moscow
    volumes:
      - ./config:/config
      - ./archive:/archive
      - ./logs:/logs
```

```sh
docker compose up -d
```

### Docker Run

```sh
docker run -d --name rtc2rec \
  --restart unless-stopped \
  -p 127.0.0.1:1984:1984 \
  -e TZ=Europe/Moscow \
  -v "$PWD/config:/config" \
  -v "$PWD/archive:/archive" \
  -v "$PWD/logs:/logs" \
  rtc2rec:local
```

Open [the home page](http://127.0.0.1:1984/) on the host. Select **Full record** for the camera, then open **records** to browse the archive. For ONVIF motion recording, see [recording settings](../README.md#recorder).

## Host files and logs

Keep all three directories writable by the container and reuse them when recreating it. Changes made in the web interface persist in **config/go2rtc.yaml**. Set **Archive root** to **/archive** inside the container so recordings go to **./archive** on the host.

Follow the application log from the host. If the file is missing, check write permissions on **./logs**. When the file cannot be opened, rtc2rec keeps application logs in memory only.

```sh
tail -F ./logs/rtc2rec.log
```

rtc2rec appends to this file across container restarts. If you rotate logs on the host, restart the container after renaming the file so rtc2rec opens a new one. To use Docker’s log driver instead, remove **log.output** and restart the container. The default destination is standard error.
