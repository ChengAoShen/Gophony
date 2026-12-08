// Package app is Gophony: its windows, its player and the services that
// follow it. The command in the repository's root runs it.
package app

import (
	_ "embed"
	"gophony/internal/config"
	"gophony/internal/i18n"
	"gophony/internal/lyrics"
	"gophony/internal/ytm"
	"log"
	"net/url"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

const (
	appName    = "Gophony"
	homeURL    = "https://music.youtube.com/"
	repoURL    = "https://github.com/ChengAoShen/Gophony"
	appVersion = "0.2.2"
	signURL    = "https://accounts.google.com/ServiceLogin?service=youtube&continue=https%3A%2F%2Fmusic.youtube.com%2F"
)

const isMac = runtime.GOOS == "darwin"

//go:embed inject/bridge.js
var bridgeJS string

//go:embed inject/style.css
var styleCSS string

// appIconPNG is the app's icon, which Main is given.
var appIconPNG []byte

var (
	player    = newPlayer()
	settings  *config.Store
	native    *nativeApp
	mainWin   *mygo.Window  // the native window
	playerWV  *mygo.WebView // YouTube Music's player, embedded in mainWin (hidden except in MV mode)
	signInWin *mygo.Window  // temporary Google sign-in window
	mini      *miniPlayer
	tray      *appTray
	quitting  bool // set on the main thread when a quit starts
)

// Main runs the app, with icon, the PNG of its icon, until it quits.
func Main(icon []byte) {
	appIconPNG = icon
	if !mygo.App.RequestSingleInstanceLock() {
		return // the running instance comes to the front
	}
	mygo.App.OnSecondInstance(func([]string, string) { showMain() })

	dir, err := mygo.App.Path(mygo.PathUserData)
	initLog(dir)
	if err != nil {
		log.Println("settings:", err)
	}
	settings = config.Load(dir)
	useProxy(settings.Get().Proxy)
	log.Printf("proxy: custom=%v", settings.Get().Proxy != "")
	lyrics.UserAgent = appName + " " + appVersion + " (" + repoURL + ")"
	startServices(player)
	mygo.Bind(&Bridge{p: player})
	mygo.App.SetMenu(appMenu())

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	mygo.App.OnQuitCanceled(func() { quitting = false })
	mygo.App.OnActivate(func(bool) { showMain() })
	mygo.App.OnDidBecomeActive(func() { mygo.ClearNotifications() })
	// The player window stays open, hidden, so closing the main window
	// never quits by itself; without a tray, Windows and Linux quit then.
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })

	mygo.App.WhenReady(ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func playerPage() *mygo.Page {
	if playerWV == nil || playerWV.IsDestroyed() {
		return nil
	}
	return playerWV.Page()
}

func ready() {
	api := ytm.New(playerPage)
	startUpdates()
	player.setPage(playerPage)

	native = newNativeApp(player, api)
	mainWin = native.open(1240, 800)
	if len(appIconPNG) > 0 {
		if isMac {
			_ = mygo.App.Dock.SetIcon(appIconPNG)
		}
		_ = mainWin.SetIcon(appIconPNG)
	}
	playerWV = newPlayerWebView(mainWin, api)
	native.playerWV = playerWV

	mainWin.OnClose(func(e *mygo.CloseEvent) {
		if quitting {
			return
		}
		if isMac || (settings.Get().CloseToTray && tray != nil) {
			e.PreventDefault()
			native.setVideoMode(false)
			mainWin.Hide()
			return
		}
		mygo.App.Quit()
	})

	mini = newMiniPlayer(player, settings)
	mini.app = native
	tray = newAppTray(player, settings)
	connectNowPlaying(player)
	connectNotifications(player, settings)
	applySettings(settings.Get())
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		settings.Flush()
		unregisterShortcuts()
		mygo.NowPlaying.Clear()
	})
}

// windowMenu is the Window menu, with Close Window (⌘W) on macOS too,
// where the default Window menu leaves it to a File menu Gophony has not:
// the main window then hides, as its close button does.
func windowMenu() *mygo.MenuItem {
	if !isMac {
		return &mygo.MenuItem{Role: mygo.RoleWindowMenu}
	}
	return &mygo.MenuItem{Role: mygo.RoleWindowMenu, Submenu: []*mygo.MenuItem{
		{Role: mygo.RoleMinimize},
		{Role: mygo.RoleZoom},
		mygo.Separator(),
		{Role: mygo.RoleClose},
		mygo.Separator(),
		{Role: mygo.RoleFront},
	}}
}

// setPageLanguage makes the player page ask YouTube Music in lang from now
// on: the next track, the queue.
func setPageLanguage(lang string) {
	mygo.RunOnMain(func() {
		if p := playerPage(); p != nil {
			go p.Eval("window.__gophonyHL = " + jsString(lang))
		}
	})
}

func preloadScript() string {
	var b strings.Builder
	b.WriteString("(() => {\n")
	b.WriteString("if (location.hostname !== 'music.youtube.com') return;\n")
	b.WriteString("const css = ")
	b.WriteString(jsString(styleCSS))
	b.WriteString(";\nconst add = () => { const s = document.createElement('style'); s.id = 'gophony-style'; s.textContent = css; (document.head || document.documentElement).appendChild(s); };\n")
	b.WriteString("if (document.documentElement) add(); else document.addEventListener('readystatechange', add, { once: true });\n")
	b.WriteString("document.documentElement && document.documentElement.classList.add('gophony');\n")
	b.WriteString("})();\n")
	if nativeMediaSession {
		b.WriteString("window.__gophonyNativeSession = true;\n")
	}
	b.WriteString("window.__gophonyHL = " + jsString(i18n.Current()) + ";\n")
	b.WriteString(bridgeJS)
	return b.String()
}

// jsString quotes s as a JavaScript string literal.
func jsString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "`", "\\`", "${", "\\${")
	return "`" + r.Replace(s) + "`"
}

// newPlayerWebView creates YouTube Music's web player as an embedded web view
// inside mainWin. It stays hidden during normal listening (playing in the
// background with zero video overhead) and appears seamlessly inside Now
// Playing when the user switches to Video (MV) mode.
func newPlayerWebView(host *mygo.Window, api *ytm.API) *mygo.WebView {
	opts := mygo.WebViewOptions{
		URL:             homeURL,
		BackgroundColor: "#030303",
		Page: mygo.PageOptions{
			PreloadScript:        preloadScript(),
			TrustedOrigins:       []string{"https://music.youtube.com"},
			BackgroundThrottling: mygo.ThrottlingOff, // plays while hidden
			Autoplay:             mygo.AutoplayAllow,
		},
	}
	if runtime.GOOS != "windows" {
		// WKWebView and WebKitGTK name no browser in their user agent, and
		// Google serves such views an older site and refuses sign-in.
		opts.Page.UserAgentSuffix = "Version/26.0 Safari/605.1.15"
	}
	wv, err := host.NewWebView(opts)
	if err != nil {
		log.Fatal("player webview:", err)
	}
	page := wv.Page()

	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		u, err := url.Parse(e.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || allowedHost(u.Hostname()) {
			return
		}
		if e.UserInitiated {
			e.PreventDefault()
			go mygo.Shell.OpenExternal(e.URL)
		}
	})
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if u, err := url.Parse(req.URL); err == nil && isGoogleAccounts(u.Hostname()) {
			return &mygo.WindowOptions{Width: 520, Height: 720, Title: tr("signin.title")}
		}
		if req.UserInitiated {
			go mygo.Shell.OpenExternal(req.URL)
		}
		return nil
	})
	// Back on YouTube Music, after loading or signing in: sync EQ & account state.
	page.OnDidFinishLoad(func() {
		if !strings.HasPrefix(page.URL(), homeURL) {
			return
		}
		player.SetEQ(settings.Get())
		if native != nil && native.videoMode {
			player.SetVideoMode(true)
		}
		go func() {
			acc := api.Account()
			mygo.RunOnMain(func() {
				if native != nil {
					// Another channel of the same Google account: what was
					// loaded belongs to the one before.
					if acc.LoggedIn && native.loggedIn && native.account.Name != "" && (native.account.Name != acc.Name || native.account.Handle != acc.Handle) {
						native.channels, native.chanAsked = nil, false
						native.acct, native.acctAsked = ytm.AccountSettings{}, false
						native.reset()
						native.win.Invalidate()
					}
					native.account = acc
					native.setLoggedIn(acc.LoggedIn)
				}
			})
		}()
	})
	page.OnRenderProcessGone(func(string) { page.Reload() })

	if debugMode {
		page.SetAudioMuted(true) // tests never play sound
		startDebugServer(func() *mygo.Page { return page })
		player.OnChange(func(c Change) {
			log.Printf("debug: state %q by %q playing=%v pos=%.1f/%.1f like=%s art=%d newTrack=%v",
				c.Cur.Title, c.Cur.Artist, c.Cur.Playing, c.Cur.Position, c.Cur.Duration, c.Cur.Like, len(c.Cur.Art), c.NewTrack)
		})
	}
	return wv
}

// allowedHost reports whether the player may show pages of host:
// YouTube Music and the Google sign-in it goes through.
func allowedHost(host string) bool {
	host = strings.ToLower(host)
	for _, d := range []string{"youtube.com", "google.com", "googleusercontent.com", "gstatic.com", "youtube-nocookie.com", "ytimg.com"} {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return isGoogleAccounts(host)
}

func isGoogleAccounts(host string) bool {
	return strings.HasPrefix(strings.ToLower(host), "accounts.google.")
}

// signIn opens Google's sign-in in a dedicated window sharing the app's
// cookie store; once it lands back on YouTube Music, it closes and reloads
// the embedded player so the session takes effect immediately.
func signIn() {
	if signInWin != nil {
		signInWin.Show()
		signInWin.Focus()
		return
	}
	opts := mygo.WindowOptions{
		Title:  tr("signin.title") + " — " + appName,
		URL:    signURL,
		Width:  520,
		Height: 720,
	}
	if runtime.GOOS != "windows" {
		opts.Page.UserAgentSuffix = "Version/26.0 Safari/605.1.15"
	}
	win := mygo.NewWindow(opts)
	signInWin = win
	win.Page().OnDidFinishLoad(func() {
		if !strings.HasPrefix(win.Page().URL(), homeURL) {
			return
		}
		mygo.RunOnMain(func() {
			signInWin = nil
			win.Close()
			if pg := playerPage(); pg != nil {
				pg.Reload()
			}
			showMain()
		})
	})
	win.OnClose(func(*mygo.CloseEvent) {
		if signInWin == win {
			signInWin = nil
		}
	})
}

func signOut() {
	go func() {
		if err := mygo.App.ClearBrowsingData(); err != nil {
			log.Println("sign out:", err)
		}
		mygo.RunOnMain(func() {
			if pg := playerPage(); pg != nil {
				pg.LoadURL(homeURL)
			}
			if native != nil {
				native.account = ytm.Account{}
				native.setLoggedIn(false)
			}
		})
	}()
}

func toggleVideoMode() {
	if native == nil {
		return
	}
	showMain()
	if !native.nowPlaying {
		native.setNowPlaying(true)
		native.setVideoMode(true)
	} else {
		native.setVideoMode(!native.videoMode)
	}
	if mainWin != nil {
		mainWin.Invalidate()
	}
}

func showMain() {
	if mainWin == nil {
		return
	}
	if mainWin.IsMinimized() {
		mainWin.Restore()
	}
	mainWin.Show()
	mainWin.Focus()
}

// toggleMini switches between the main window and the mini player, as
// Apple Music's MiniPlayer does: one shows, the other hides. The main
// window hides only where it can be found again (the Dock, a tray icon);
// the music goes on, as when it is closed to the tray.
func toggleMini() {
	if mini == nil {
		return
	}
	if mini.win != nil && mini.win.IsVisible() {
		mini.win.Hide()
		showMain()
		return
	}
	mini.show()
	if mainWin != nil && (isMac || tray != nil) {
		native.setVideoMode(false)
		mainWin.Hide()
	}
}

// applySettings makes the app match the settings, after a change.
// shownLang is the language the pages were fetched in.
var shownLang string

func applySettings(s config.Settings) {
	player.SetEQ(s)
	presence.Update()
	if mainWin == nil && mini == nil && tray == nil {
		return
	}
	if l := i18n.Current(); l != shownLang {
		first := shownLang == ""
		shownLang = l
		setPageLanguage(l)
		// The pages came in the old language: fetch them again.
		mygo.RunOnMain(func() {
			if first {
				return
			}
			if native != nil {
				native.reset()
			}
		})
	}
	mygo.RunOnMain(func() {
		unregisterShortcuts()
		if s.GlobalShortcuts {
			registerShortcuts(player)
		}
		mygo.App.SetMenu(appMenu())
		if mainWin != nil {
			mainWin.Invalidate()
		}
		if mini != nil {
			mini.setOnTop(s.MiniPlayerOnTop)
			if mini.win != nil {
				mini.win.Invalidate()
			}
		}
		if tray != nil {
			tray.refresh(player.Snapshot())
		}
	})
}

// appMenuMac is the app's menu on macOS, with "Check for Updates…" after
// About, where Mac apps have it.
func appMenuMac() *mygo.MenuItem {
	sub := []*mygo.MenuItem{{Role: mygo.RoleAbout}}
	if updatesEnabled() {
		sub = append(sub, &mygo.MenuItem{Label: tr("update.menu"), Click: func(*mygo.MenuItem, *mygo.Window) {
			showMain()
			if native != nil {
				native.router.Push("/settings")
			}
			checkForUpdates(true)
		}})
	}
	sub = append(sub,
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleServices},
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleHide},
		&mygo.MenuItem{Role: mygo.RoleHideOthers},
		&mygo.MenuItem{Role: mygo.RoleUnhide},
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleQuit},
	)
	return &mygo.MenuItem{Role: mygo.RoleAppMenu, Submenu: sub}
}

func appMenu() *mygo.Menu {
	do := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { fn() }
	}
	nav := func(path string) func() {
		return func() {
			if native != nil {
				showMain()
				native.router.Push(path)
				mainWin.Invalidate()
			}
		}
	}
	var items []*mygo.MenuItem
	if isMac {
		items = append(items, appMenuMac())
	}
	items = append(items,
		&mygo.MenuItem{Role: mygo.RoleEditMenu},
		&mygo.MenuItem{Label: tr("menu.controls"), Submenu: []*mygo.MenuItem{
			{Label: tr("menu.play_pause"), Accelerator: "CmdOrCtrl+P", Click: do(player.PlayPause)},
			{Label: tr("player.next"), Accelerator: "CmdOrCtrl+Right", Click: do(player.Next)},
			{Label: tr("player.previous"), Accelerator: "CmdOrCtrl+Left", Click: do(player.Previous)},
			mygo.Separator(),
			{Label: tr("menu.skip_fwd"), Accelerator: "CmdOrCtrl+Shift+Right", Click: do(func() { player.SeekBy(10) })},
			{Label: tr("menu.skip_back"), Accelerator: "CmdOrCtrl+Shift+Left", Click: do(func() { player.SeekBy(-10) })},
			mygo.Separator(),
			{Label: tr("menu.vol_up"), Accelerator: "CmdOrCtrl+Up", Click: do(func() { player.SetVolume(player.Snapshot().Volume + 10) })},
			{Label: tr("menu.vol_down"), Accelerator: "CmdOrCtrl+Down", Click: do(func() { player.SetVolume(player.Snapshot().Volume - 10) })},
			mygo.Separator(),
			{Label: tr("player.like"), Accelerator: "CmdOrCtrl+L", Click: do(player.ToggleLike)},
			{Label: tr("player.dislike"), Click: do(player.ToggleDislike)},
			mygo.Separator(),
			{Label: tr("np.open_youtube"), Accelerator: "CmdOrCtrl+Shift+Y", Click: do(player.OpenOnYouTube)},
		}},
		&mygo.MenuItem{Label: tr("menu.view"), Submenu: []*mygo.MenuItem{
			{Label: tr("nav.home"), Accelerator: "CmdOrCtrl+1", Click: do(nav("/home"))},
			{Label: tr("nav.explore"), Accelerator: "CmdOrCtrl+2", Click: do(nav("/explore"))},
			{Label: tr("nav.liked"), Accelerator: "CmdOrCtrl+3", Click: do(nav("/liked"))},
			{Label: tr("nav.playlists"), Accelerator: "CmdOrCtrl+4", Click: do(nav("/library"))},
			{Label: tr("nav.albums"), Accelerator: "CmdOrCtrl+5", Click: do(nav("/albums"))},
			{Label: tr("nav.artists"), Accelerator: "CmdOrCtrl+6", Click: do(nav("/artists"))},
			mygo.Separator(),
			{Label: tr("menu.toggle_sidebar"), Accelerator: "CmdOrCtrl+\\", Click: do(func() {
				if native != nil {
					showMain()
					native.sidebarCollapsed = !native.sidebarCollapsed
					mainWin.Invalidate()
				}
			})},
			mygo.Separator(),
			{Label: tr("menu.now_playing_lyrics"), Accelerator: "CmdOrCtrl+Shift+L", Click: do(func() {
				if native != nil {
					showMain()
					native.setNowPlaying(!native.nowPlaying)
					mainWin.Invalidate()
				}
			})},
			{Label: tr("menu.mv"), Accelerator: "CmdOrCtrl+Shift+V", Click: do(toggleVideoMode)},
			{Label: tr("player.equalizer"), Accelerator: "CmdOrCtrl+Shift+E", Click: do(func() {
				if native != nil {
					showMain()
					native.setNowPlaying(false)
					native.toggleSheet("eq")
					mainWin.Invalidate()
				}
			})},
			{Label: tr("menu.settings_dots"), Accelerator: "CmdOrCtrl+,", Click: do(func() {
				if native != nil {
					native.setNowPlaying(false)
				}
				nav("/settings")()
			})},
			mygo.Separator(),
			{Label: tr("player.mini_player"), Accelerator: "CmdOrCtrl+Shift+M", Click: do(toggleMini)},
			{Label: tr("player.desktop_lyrics"), Accelerator: "CmdOrCtrl+Shift+D", Click: do(toggleDesktopLyrics)},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		&mygo.MenuItem{Label: tr("menu.account"), Submenu: []*mygo.MenuItem{
			{Label: tr("menu.signin_dots"), Click: do(signIn)},
			{Label: tr("settings.sign_out"), Click: do(signOut)},
		}},
		windowMenu(),
		&mygo.MenuItem{Label: tr("menu.help"), Submenu: []*mygo.MenuItem{
			{Label: tr("menu.on_github"), Click: do(func() { go mygo.Shell.OpenExternal(repoURL) })},
			{Label: tr("menu.report"), Click: do(func() { go mygo.Shell.OpenExternal(repoURL + "/issues/new") })},
		}},
	)
	return mygo.NewMenu(items)
}
