# openbooks-abs Docker

## Image Variants

| Tag | Description |
|-----|-------------|
| `ghcr.io/jeeftor/openbooks-abs:latest` | Minimal image. No post-processing. |
| `ghcr.io/jeeftor/openbooks-abs:latest-calibre` | Includes Calibre CLI and audiobook-organizer. Runs the `abo-pipeline` post-processor on every downloaded EPUB by default. |
| `ghcr.io/jeeftor/openbooks:latest` | Backwards-compatible alias for the minimal image. |
| `ghcr.io/jeeftor/openbooks:latest-calibre` | Backwards-compatible alias for the Calibre image. |

Semver tags follow the same pattern: `v1.2.3` and `v1.2.3-calibre`.

All downloads are always saved to the mounted volume — there is no temporary mode.

## Quick Start

```bash
docker run -p 8080:80 \
  -v ./books:/books \
  ghcr.io/jeeftor/openbooks-abs:latest \
  server --name my_irc_name --dir /books --port 80
```

## With Calibre Polish and Organization (recommended)

The calibre image runs `abo-pipeline` automatically after each download. The pipeline first runs `ebook-polish`, then uses audiobook-organizer in flat mode to place the book under `/books` in an author/title layout. Pipeline output is appended to `/books/.abo-pipeline.log`:

```bash
docker run -p 8080:80 \
  -v ./books:/books \
  ghcr.io/jeeftor/openbooks-abs:latest-calibre
```

To customise post-processing, override the command. This example bypasses `abo-pipeline` and runs `ebook-polish` directly:

```bash
docker run -p 8080:80 \
  -v ./books:/books \
  ghcr.io/jeeftor/openbooks-abs:latest-calibre \
  server --name my_irc_name --dir /books --port 80 \
  --post-process-cmd "ebook-polish,--embed-fonts,--subset-fonts,--smarten-punctuation,--upgrade-book,--remove-unused-css,--compress-images,--add-soft-hyphens"
```

## Docker Compose

```yaml
services:
  openbooks-abs:
    image: ghcr.io/jeeftor/openbooks-abs:latest-calibre
    container_name: openbooks-abs
    ports:
      - "8080:80"
    volumes:
      - books:/books
    restart: unless-stopped
    environment:
      - BASE_PATH=/openbooks-abs/
    command: >
      server
      --dir /books
      --port 80
      --replace-space .

volumes:
  books:
```

## Flags

| Flag | Description |
|------|-------------|
| `--name` | Optional IRC username prefix. If omitted, a random guest name is generated. |
| `--dir` | Directory where books are saved (default: `/books`) |
| `--port` | HTTP port to listen on (default: `80`) |
| `--organize-downloads` | Organize into `Author/Series/Title/` subdirectories using EPUB metadata |
| `--replace-space` | Replace spaces in directory names (e.g. `.` or `-`) |
| `--post-process-cmd` | Command to run after each download, file path appended as last arg. Comma-separated: `cmd,--flag1,--flag2` |
| `--basepath` | Base path for reverse proxy (e.g. `/openbooks-abs/`) |
| `--searchbot` | IRC search bot name (default: `search`, fallback: `searchook`) |
| `--searchbot-fallback` | Fallback bot — retried once per search on primary timeout; also takes over after repeated primary failures (default: `searchook`, empty disables) |
| `--search-response-timeout` / `--search-result-timeout` | Search watchdog timeouts (defaults: `2m` / `5m`) |
| `--rate-limit` | Seconds between searches (minimum 10) |

## Behind a Reverse Proxy

Set the `BASE_PATH` environment variable to your subpath:

```yaml
environment:
  - BASE_PATH=/openbooks-abs/
```
