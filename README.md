<p align="center">
  <img src="resources/icon.png" alt="Gophony" width="128" height="128" />
</p>

<h1 align="center">Gophony</h1>

<p align="center">
  <strong>The native desktop app YouTube Music never had.</strong><br>
  Native GPU UI · Material Design 3 · Synced Lyrics · 10-Band EQ · ~20 MB, zero Electron.
</p>

<p align="center">
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/github/v/release/ChengAoShen/gophony?style=flat-square&color=E8264A&label=release" alt="Release"></a>
  <a href="https://github.com/ChengAoShen/gophony/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/ChengAoShen/gophony/release.yml?branch=main&style=flat-square&label=CI" alt="CI"></a>
  <a href="https://github.com/ChengAoShen/gophony/releases"><img src="https://img.shields.io/github/downloads/ChengAoShen/gophony/total?style=flat-square&color=00ADD8&label=downloads" alt="Downloads"></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-6750A4?style=flat-square" alt="Platforms">
  <a href="https://github.com/egoist/mygo"><img src="https://img.shields.io/badge/built%20with-Go%20%2B%20MyGo-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Built with Go and MyGo"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/ChengAoShen/gophony?style=flat-square" alt="MIT License"></a>
</p>

<p align="center">
  <a href="https://awesomemygo.dev/apps/gophony"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center">
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/badge/macOS-Apple%20Silicon-1F1F1F?style=for-the-badge&logo=apple&logoColor=white" alt="Download for macOS (Apple Silicon)"></a>
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/badge/macOS-Intel-1F1F1F?style=for-the-badge&logo=apple&logoColor=white" alt="Download for macOS (Intel)"></a>
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/badge/Download%20for-Windows-0078D4?style=for-the-badge&logo=windows&logoColor=white" alt="Download for Windows"></a>
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/badge/Download%20for-Linux-E95420?style=for-the-badge&logo=linux&logoColor=white" alt="Download for Linux"></a>
</p>

<p align="center">
  <sub>Buttons open the <a href="https://github.com/ChengAoShen/gophony/releases/latest">latest release</a>; which file to pick is <a href="#install">listed below</a>.</sub>
</p>

<p align="center">
  English · <a href="README.zh-CN.md">简体中文</a> · <a href="https://chengaoshen.github.io/gophony/">Website</a>
</p>

<p align="center">
  <img src="docs/home.png" alt="Gophony: the home page in the light theme" width="900" />
</p>

## Why I built Gophony

Apple Music recently switched to a new icon (black and white, and honestly not pretty), and Google started offering a **$8.99/month student plan that bundles Gemini with YouTube Premium**. So I tried replacing Apple Music with YouTube Music.

I was pleasantly surprised by how much it has: on top of the official releases, all the live sessions, covers and remixes that only exist on YouTube. What shocked me was that **it has no proper desktop app**. I downloaded a popular third-party client (I honestly thought it was the official one), but it felt rough: it couldn't even get the macOS traffic-light buttons right.

So I built my own, for macOS, Windows and Linux: **Gophony**.

And no, it's not yet another Electron or Tauri wrapper around the website (what would be the point of that over just opening the web player?). Gophony is built with [MyGo](https://github.com/egoist/mygo): the whole interface is drawn on the GPU, so it stays small, looks sharp and animates smoothly, at up to 120 Hz on ProMotion displays. Google's Go, building a desktop app for Google's YouTube Music, felt about right.

I also added a 10-band equalizer and floating desktop lyrics. I hope you like it.

## Highlights

| | |
|---|---|
| ⚡ **Native GPU UI, zero Electron** | Drawn directly on the GPU (Metal, Direct3D, OpenGL) via MyGo. Every page is a virtualized list—a 5,000-song playlist scrolls as smoothly as a 10-song album. |
| 🔐 **Your Google account, untouched** | Sign in with Google: your library, likes, mixes, history, and YouTube Premium high-bitrate Opus audio work identically to the official web player. |
| 🎮 **Discord status** | Shows the song you're listening to on your Discord profile, with its cover and time left. One switch in Settings turns it off. |
| 📦 **Tiny footprint** | One ~20 MB binary per platform and architecture—separate macOS builds for Apple Silicon and Intel, so you only download yours. |
| 🎬 **Seamless Song ↔ MV mode & YouTube links** | Switch between album art and the official 16:9 HD Music Video right inside Now Playing without interrupting audio; paste any `youtube.com` / `youtu.be` link into Search to play immediately, or jump to YouTube at the current timestamp. |
| 🎤 **Smooth synced lyrics** | Full-window Now Playing with a slowly drifting blurred backdrop, spring-physics staggered lyric scrolling, progressive depth blur, and click-to-seek. |
| 📝 **Lyrics your way, and the comments** | Pick another version of a song's lyrics (synced, plain, or romanized) when the automatic one isn't right; read the song's YouTube comments right in Now Playing. |
| 🎧 **Last.fm scrobbling** | Connect your Last.fm account in Settings (with your own Last.fm API key), and what you listen to lands on your profile. |

<table>
  <tr>
    <td><img src="docs/lyrics.png" alt="Now Playing with synced lyrics" /></td>
    <td><img src="docs/album.png" alt="An album page" /></td>
  </tr>
  <tr>
    <td><img src="docs/equalizer.png" alt="The equalizer, in the dark theme" /></td>
    <td><img src="docs/settings.png" alt="Settings" /></td>
  </tr>
  <tr>
    <td><img src="docs/home-dark.png" alt="The home page in the dark theme" /></td>
    <td><img src="docs/artist.png" alt="An artist page" /></td>
  </tr>
</table>

<p align="center">
  <img src="docs/mini-player.png" alt="The mini player" width="460" />
</p>

## Gophony vs. the alternatives

There are good YouTube Music clients already; here is how they differ, so you can pick the one that suits you.

| | Native UI | No bundled browser | Official YouTube Music player | Desktop lyrics |
|---|:---:|:---:|:---:|:---:|
| **Gophony** | ✅ | ✅ | ✅ | ✅ |
| Pear Desktop | ❌ | ❌ | ✅ | ❌ |
| YTMDesktop | ❌ | ❌ | ✅ | ❌ |
| ytm-rs | ✅ | ✅ | ❌ | ❌ |
| YTubic | ❌ | ✅ | ❌ | ❌ |

## How it works

Gophony is written in pure Go with [MyGo](https://github.com/egoist/mygo)—no Electron, no Node, no cgo:

- **Native UI**: Drawn directly on the GPU with custom Material 3 tokens, CIELAB LCh tonal palettes (`ui_palette.go`), spring animations, and virtualized lists.
- **Catalog & Library**: Fetched from YouTube Music's own web API using your authenticated session.
- **Audio Playback**: Powered by YouTube Music's official web player inside a hidden system WebView. Nothing is downloaded, ripped, or re-encoded—Premium Opus quality, DRM, radio, and history work exactly as Google serves them.
- **JS Bridge & Web Audio EQ**: A tiny injected bridge (`internal/app/inject/bridge.js`) forwards playback controls, shims `navigator.mediaSession` to prevent duplicate OS entries, and applies the 10-band Web Audio EQ + limiter.
- **Lyrics**: Synced lyrics come from [LRCLIB](https://lrclib.net) (sending only title, artist, album, and duration), falling back to YouTube Music's own lyrics.

## Keyboard shortcuts

| | In-app | Global (anywhere) |
|---|---|---|
| Play / Pause | `Space`, `⌘P` | `⌘⌥P` |
| Next / Previous | `⌘→` / `⌘←` | `⌘⌥→` / `⌘⌥←` |
| Skip 10 s | `→` / `←`, `⌘⇧→` / `⌘⇧←` | |
| Volume | `⌘↑` / `⌘↓` | |
| Like | `⌘L` | `⌘⌥L` |
| Search | `⌘F` | |
| Refresh page | `⌘R` | |
| Home · Explore · Liked · Playlists · Albums · Artists | `⌘1` … `⌘6` | |
| Now Playing & lyrics | `⌘⇧L` | |
| Song ↔ Video (MV) mode | `⌘⇧V` | |
| Open on YouTube (at current time) | `⌘⇧Y` | |
| Equalizer | `⌘⇧E` | |
| Settings | `⌘,` | |
| Mini player | `⌘⇧M` | `⌘⌥M` |
| Desktop lyrics | `⌘⇧D` | |
| Close Now Playing | `Esc` | |

On Windows and Linux, `⌘` is `Ctrl` and `⌥` is `Alt`. Hardware media keys always work.

## Install

Download the latest build for your platform from [Releases](https://github.com/ChengAoShen/gophony/releases/latest).

| Platform | Requirements |
|---|---|
| **macOS 12+** | None. Pick `arm64` for Apple Silicon (M1 and later) or `amd64` for Intel Macs |
| **Windows 10 / 11** | WebView2 Runtime (pre-installed on Windows 11) |
| **Linux (x64, arm64)** | GTK 3 & WebKitGTK 4.1 (`libwebkit2gtk-4.1-0` on Debian/Ubuntu, `webkit2gtk4.1` on Fedora, `webkit2gtk-4.1` on Arch); tray requires `libayatana-appindicator3` |

## Build from source

Requires only [Go](https://go.dev/dl/) 1.27+ (no cgo, no Node.js):

```sh
git clone https://github.com/ChengAoShen/gophony
cd gophony
go tool mygo dev      # run with live reload
go tool mygo build    # package for this machine (.app/.dmg, .exe, .deb/.rpm/.tar.gz)
go test ./...         # headless UI & unit tests
```

Cross-build all platforms from a single machine:
```sh
go tool mygo build -platform darwin/arm64,darwin/amd64,windows/amd64,linux/amd64
```

Where things are:

| Path | What |
|---|---|
| `main.go` | Starts the app |
| `internal/app` | The app: startup, the player that drives the hidden YouTube Music page, and the interface (`ui_*.go`: window, sidebar, player bar, pages, Now Playing, settings, mini player), tray, media keys and notifications |
| `internal/app/inject` | The script and styles put into the YouTube Music page |
| `internal/ytm` | YouTube Music's API: pages, search, library, comments, links |
| `internal/lyrics` | Lyrics from LRCLIB and YouTube Music |
| `internal/lastfm`, `internal/discord` | Scrobbling and the Discord status |
| `internal/config`, `internal/i18n` | Settings, and the five languages |
| `site/` | The website |

## Roadmap

- **Mini player Picture-in-Picture (PiP)**: Expand the floating mini player into a 16:9 always-on-top MV window
- **Word-by-word synced lyrics** where available
- **Auto-updates**

## Credits & disclaimer

- Built with [MyGo](https://github.com/egoist/mygo) by egoist.
- Designed following [Material Design 3](https://m3.material.io). Icons are [Material Icons](https://github.com/google/material-design-icons) (Apache License 2.0).
- The app icon is an original illustration made for Gophony.
- Synced lyrics powered by [LRCLIB](https://lrclib.net).
- This project recognizes and supports the [LINUX DO community](https://linux.do/). Thanks to LINUX DO for giving developers a place to share technical knowledge and open source work.
- Gophony is an **unofficial** open-source app, not affiliated with, endorsed by, or sponsored by Google or YouTube. YouTube, YouTube Music, Gemini, and Material Design are trademarks of Google LLC; Apple Music is a trademark of Apple Inc. You need your own YouTube Music account; Gophony plays music exclusively through YouTube Music's official web player.

## License

[MIT](LICENSE)
