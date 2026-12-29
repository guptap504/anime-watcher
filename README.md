# Anime Watcher

A fast, native Netflix-style desktop anime streaming app built in pure Go (`CGO_ENABLED=0`) with [MyGo](https://mygo.run), embedded `libmpv`, Chromecast Media Queue support, and signed cross-platform auto-updates.

## Features

- **Netflix-Style Browse Experience:**
  - **Home:** Hero Spotlight carousel with TMDB backdrops & logos, Continue Watching, New Episodes From Your Subscriptions, Trending Now, Airing Now, Coming Soon, and Popular All-Time.
  - **Subscribed:** Track ongoing & upcoming shows with live AniList airing countdowns (`Today` / `Tomorrow` / `This Week`), `NEW EP` badges, and filter pills.
  - **History:** Recency-grouped watch history with exact episode & timestamp resume and per-episode watched markers.
  - **Show Detail Modal:** Banner art, metadata, prequel/sequel related seasons, episode grid, and one-click subscribe.
- **Built-in Manga Section (MangaDex):**
  - Top-bar **`Anime | Manga`** switcher sharing Home, Subscribed (`NEW CH` badges), History, and Search.
  - Native GPU Manga Reader supporting **Single-Page** and **Vertical Scroll** modes, exact chapter + page resume, page prefetching, and automatic external link handoff for licensed chapters.
- **Embedded Native Player (`libmpv`):**
  - Full-window Watch Mode with slide-over Episodes drawer, click-and-drag seekbar, Sub/Dub switcher, multi-server automatic failover, quality picker, Auto-Play Next Episode countdown, and auto-hiding fullscreen HUD (`Esc` exits fullscreen).
- **Chromecast & Google TV Support:**
  - Pure-Go mDNS discovery + manual IP fallback, local LAN HLS proxy (injects CDN headers, handles split audio tracks, converts ASS/SRT subtitles to WebVTT), and native Cast Media Queue (`QUEUE_LOAD`) with lazy per-episode resolution and auto-next.
- **Signed Auto-Updater:**
  - Powered by [`mygo/plugins/updater`](https://mygo.run/docs/plugins/updater) with Ed25519 signature verification against GitHub Releases.

## Downloads

Prebuilt installers and packages are published on [GitHub Releases](https://github.com/guptap504/anime-watcher/releases):

- **macOS (Apple Silicon & Intel):** `.dmg` disk image or `.app.zip` bundle
  - Requires `libmpv` (`brew install mpv`) and `curl-impersonate` (`brew install curl-impersonate`).
- **Windows (x64):** `anime-watcher-setup-<version>-amd64.exe` NSIS installer (bundles `libmpv-2.dll`).
- **Linux (x64):** `anime-watcher-<version>-linux-x86_64.AppImage` (self-updating AppImage; automatically installs `~/.local/share/applications/anime-watcher.desktop` and hicolor icons on launch; requires `libmpv2` installed via your package manager).

## Development

```bash
# Run tests
go test -count=1 ./...

# Build & install local macOS .app bundle
./scripts/install-app.sh

# Build cross-platform release artifacts locally with MyGo CLI
go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.15
mygo build -platform darwin/arm64,linux/amd64,windows/amd64
```
