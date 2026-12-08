<p align="center">
  <img src="resources/icon.png" alt="Gophony" width="128" height="128" />
</p>

<h1 align="center">Gophony</h1>

<p align="center">
  <strong>YouTube Music 一直缺的那个原生桌面客户端。</strong><br>
  原生 GPU 绘制 · Material Design 3 · 同步歌词 · 十段均衡器 · 仅约 20 MB，零 Electron。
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
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/badge/macOS-Apple%20%E8%8A%AF%E7%89%87-1F1F1F?style=for-the-badge&logo=apple&logoColor=white" alt="下载 macOS 版（Apple 芯片）"></a>
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/badge/macOS-Intel-1F1F1F?style=for-the-badge&logo=apple&logoColor=white" alt="下载 macOS 版（Intel）"></a>
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/badge/%E4%B8%8B%E8%BD%BD-Windows-0078D4?style=for-the-badge&logo=windows&logoColor=white" alt="下载 Windows 版"></a>
  <a href="https://github.com/ChengAoShen/gophony/releases/latest"><img src="https://img.shields.io/badge/%E4%B8%8B%E8%BD%BD-Linux-E95420?style=for-the-badge&logo=linux&logoColor=white" alt="下载 Linux 版"></a>
</p>

<p align="center">
  <sub>按钮会打开<a href="https://github.com/ChengAoShen/gophony/releases/latest">最新发布页</a>；该下载哪个文件见<a href="#安装">下方安装说明</a>。</sub>
</p>

<p align="center">
  <a href="README.md">English</a> · 简体中文 · <a href="https://chengaoshen.github.io/gophony/">官网</a>
</p>

<p align="center">
  <img src="docs/home.png" alt="Gophony 首页（浅色）" width="900" />
</p>

## 为什么做 Gophony

最近 Apple Music 换了新图标（黑白的，实在不好看），Google 又推出了**每月 8.99 美元、包含 Gemini 和 YouTube Premium 的学生优惠**，于是我开始尝试用 YouTube Music 替换 Apple Music。

它的曲库让我很惊喜：除了正版音源，还有大量只在 YouTube 上才有的 Live、翻唱和 Remix。但让我震惊的是，**它居然没有一个完善的桌面版**。我下载过一个很流行的第三方客户端（我一开始还以为是官方的），质量却不太行，连 macOS 的红绿灯按钮都没处理好。

所以我自己做了一个跨平台的版本：**Gophony**，支持 macOS、Windows 和 Linux。

请放心，这不是又一个 Electron 或 Tauri 的网页套壳（那和直接打开网页版又有什么区别？）。Gophony 用 [MyGo](https://github.com/egoist/mygo) 开发，整个界面由 GPU 直接绘制：体积小、显示清晰，动画流畅，在 ProMotion 屏幕上可达 120 Hz。用 Google 的 Go，给 Google 的 YouTube Music 做桌面版，也算刚刚好。

另外我还加入了十段均衡器和桌面悬浮歌词，希望大家喜欢。

## 亮点

| | |
|---|---|
| ⚡ **原生 GPU 绘制，零 Electron** | 通过 MyGo 直接在 GPU（Metal / Direct3D / OpenGL）上渲染界面。全页面虚拟化列表，5000 首的大歌单滑起来和 10 首一样丝滑。 |
| 🔐 **原汁原味的 Google 账号与音质** | 登录你的 Google 账号即可同步资料库、点赞、推荐与历史；Premium 账号直接享受官方高音质 Opus 流，无广告、无转码。 |
| 🎮 **Discord 状态** | 在你的 Discord 资料上显示正在听的歌、封面和剩余时间，设置里一个开关即可关闭。 |
| 📦 **极其轻巧** | 每个平台、每种架构都是约 20 MB 的单个程序；macOS 分 Apple 芯片和 Intel 两个版本，只需下载自己的那一个。 |
| 🎬 **歌曲 ↔ MV 无缝切换与 YouTube 联动** | 在“正在播放”中一键把封面切换为 16:9 高清 MV 舞台，切换不断音；搜索框直接粘贴 `youtube.com` / `youtu.be` 链接立即播放，并支持带时间戳一键跳到 YouTube。 |
| 🎤 **流畅的同步歌词** | 全窗口“正在播放”视图：缓缓漂移的封面弥散背景、弹簧错峰滚动的同步歌词、按距离渐进景深模糊，点任意一行直接跳转。 |
| 📝 **歌词版本可选，还有评论区** | 自动选的歌词不对时，可以换成其他版本（同步、纯文本或拼音）；在“正在播放”里直接看这首歌的 YouTube 评论。 |
| 🎧 **Last.fm 记录** | 在设置里连接 Last.fm 账号（需要你自己的 Last.fm API key），你听的歌会同步到你的 Last.fm 主页。 |

<table>
  <tr>
    <td><img src="docs/lyrics.png" alt="正在播放与同步歌词" /></td>
    <td><img src="docs/album.png" alt="专辑页" /></td>
  </tr>
  <tr>
    <td><img src="docs/equalizer.png" alt="均衡器（深色）" /></td>
    <td><img src="docs/settings.png" alt="设置" /></td>
  </tr>
  <tr>
    <td><img src="docs/home-dark.png" alt="首页（深色）" /></td>
    <td><img src="docs/artist.png" alt="歌手页" /></td>
  </tr>
</table>

<p align="center">
  <img src="docs/mini-player.png" alt="迷你播放器" width="460" />
</p>

## 和其他客户端对比

YouTube Music 已经有一些不错的第三方客户端，下面是它们的区别，方便你挑适合自己的那个。

| | 原生界面 | 不内置浏览器 | 官方播放器播放 | 桌面悬浮歌词 |
|---|:---:|:---:|:---:|:---:|
| **Gophony** | ✅ | ✅ | ✅ | ✅ |
| Pear Desktop | ❌ | ❌ | ✅ | ❌ |
| YTMDesktop | ❌ | ❌ | ✅ | ❌ |
| ytm-rs | ✅ | ✅ | ❌ | ❌ |
| YTubic | ❌ | ✅ | ❌ | ❌ |

## 原理

Gophony 使用纯 Go 和 [MyGo](https://github.com/egoist/mygo) 构建——不需要 Electron、不需要 Node，也不需要 cgo：

- **原生界面**：由程序直接在 GPU 上绘制，配套自研的 Material 3 设计令牌、CIELAB LCh 色调板生成器（`ui_palette.go`）、弹簧动效与虚拟列表。
- **页面数据**：使用你的登录态直接请求 YouTube Music 官方网页接口。
- **音频播放**：由隐藏的系统 WebView 运行 YouTube Music 官方网页播放器完成。不抓流、不下载、不二次编码——Premium 高码率 Opus、DRM、电台队列和播放历史都与官方完全一致，YouTube 改格式也不会失效。
- **轻量桥接与 EQ**：极简注入脚本（`internal/app/inject/bridge.js`）负责指令同步、接管 `navigator.mediaSession` 避免系统重复显示，并在 Web Audio 层实现十段均衡器与限幅器。
- **同步歌词**：优先从开放歌词库 [LRCLIB](https://lrclib.net) 获取同步歌词（仅发送曲名、歌手、专辑与时长），无匹配时回退到 YouTube Music 自带歌词。

## 快捷键

| | 应用内 | 全局（任意应用可用） |
|---|---|---|
| 播放 / 暂停 | `空格`、`⌘P` | `⌘⌥P` |
| 下一首 / 上一首 | `⌘→` / `⌘←` | `⌘⌥→` / `⌘⌥←` |
| 快进 / 快退 10 秒 | `→` / `←`、`⌘⇧→` / `⌘⇧←` | |
| 音量 | `⌘↑` / `⌘↓` | |
| 喜欢 | `⌘L` | `⌘⌥L` |
| 搜索 | `⌘F` | |
| 刷新当前页 | `⌘R` | |
| 首页 · 探索 · 喜欢 · 歌单 · 专辑 · 歌手 | `⌘1` … `⌘6` | |
| 正在播放与歌词 | `⌘⇧L` | |
| 切换歌曲 / MV 视频模式 | `⌘⇧V` | |
| 带当前进度在 YouTube 打开 | `⌘⇧Y` | |
| 均衡器 | `⌘⇧E` | |
| 设置 | `⌘,` | |
| 迷你播放器 | `⌘⇧M` | `⌘⌥M` |
| 桌面歌词 | `⌘⇧D` | |
| 关闭“正在播放” | `Esc` | |

Windows 和 Linux 上 `⌘` 为 `Ctrl`，`⌥` 为 `Alt`。键盘媒体键始终生效。

## 安装

从 [Releases](https://github.com/ChengAoShen/gophony/releases/latest) 下载对应平台版本：

| 平台 | 运行依赖 |
|---|---|
| **macOS 12+** | 无。Apple 芯片（M1 及以后）选 `arm64`，Intel Mac 选 `amd64` |
| **Windows 10 / 11** | WebView2 运行时（Windows 11 已自带） |
| **Linux（x64 / arm64）** | GTK 3 与 WebKitGTK 4.1（Debian/Ubuntu 装 `libwebkit2gtk-4.1-0`，Fedora 装 `webkit2gtk4.1`，Arch 装 `webkit2gtk-4.1`）；托盘需 `libayatana-appindicator3` |

## 从源码构建

仅需 [Go](https://go.dev/dl/) 1.27+（无 cgo，无 Node.js）：

```sh
git clone https://github.com/ChengAoShen/gophony
cd gophony
go tool mygo dev      # 开发运行（热重载）
go tool mygo build    # 打包本机安装程序（.app/.dmg、.exe、.deb/.rpm/.tar.gz）
go test ./...         # 无窗口 UI 与单元测试
```

单机一键交叉构建全平台：
```sh
go tool mygo build -platform darwin/arm64,darwin/amd64,windows/amd64,linux/amd64
```

代码在哪里：

| 路径 | 内容 |
|---|---|
| `main.go` | 启动入口 |
| `internal/app` | 应用本体：启动、驱动隐藏 YouTube Music 网页的播放器，以及界面（`ui_*.go`：窗口、侧边栏、播放栏、各页面、正在播放、设置、迷你播放器）、托盘、媒体键和通知 |
| `internal/app/inject` | 注入 YouTube Music 网页的脚本和样式 |
| `internal/ytm` | YouTube Music 接口：页面、搜索、资料库、评论、链接 |
| `internal/lyrics` | 歌词（LRCLIB 与 YouTube Music） |
| `internal/lastfm`、`internal/discord` | Last.fm 记录与 Discord 状态 |
| `internal/config`、`internal/i18n` | 设置与五种语言 |
| `site/` | 官网 |

## 路线图

- **迷你播放器画中画（PiP）**：支持将悬浮迷你播放器一键展开为 16:9 置顶 MV 小窗
- **逐字同步歌词**（支持逐字时间轴的曲目）
- **自动更新**

## 致谢与声明

- 基于 egoist 的 [MyGo](https://github.com/egoist/mygo) 构建。
- 基于 Google 开放设计系统 [Material Design 3](https://m3.material.io) 设计；图标采用 [Material Icons](https://github.com/google/material-design-icons)（Apache License 2.0）。
- 应用图标为 Gophony 原创插画。
- 同步歌词由 [LRCLIB](https://lrclib.net) 提供。
- 本项目认可并支持 [LINUX DO 社区](https://linux.do/)，感谢它为开发者提供技术交流与开源分享的平台。
- Gophony 是**非官方**开源项目，与 Google、YouTube 无任何关联，也未获得其认可或赞助。YouTube、YouTube Music、Gemini、Material Design 为 Google LLC 商标，Apple Music 为 Apple Inc. 商标。使用本应用需要你自己的 YouTube Music 账号；音乐播放完全通过 YouTube Music 官方网页播放器完成。

## 许可

[MIT](LICENSE)
