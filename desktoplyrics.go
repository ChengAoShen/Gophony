package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Desktop lyrics: the line being sung, floating over the desktop and every
// window, as the desktop lyrics of the music players people know. The
// window is transparent: under the pointer it shows a dark plate, to drag
// it by, and buttons to lock it in place or close it. Locked, it lets the
// mouse through to what is behind; showing it again unlocks it.

const (
	desktopLyricsW = 900
	desktopLyricsH = 84
)

type desktopLyrics struct {
	win    *mygo.Window
	app    *nativeApp
	p      *Player
	locked bool
}

var dlyrics *desktopLyrics

// desktopLyricsShown reports whether the desktop lyrics are on screen.
func desktopLyricsShown() bool {
	return dlyrics != nil && dlyrics.win != nil && dlyrics.win.IsVisible()
}

// toggleDesktopLyrics shows the desktop lyrics, or hides them.
func toggleDesktopLyrics() {
	if desktopLyricsShown() {
		dlyrics.win.Hide()
	} else {
		if dlyrics == nil {
			dlyrics = &desktopLyrics{app: native, p: player}
			// A new track, a seek, a pause: the line shown changes.
			player.OnChange(func(Change) {
				mygo.RunOnMain(func() {
					if desktopLyricsShown() {
						dlyrics.win.Invalidate()
					}
				})
			})
		}
		dlyrics.show()
	}
	if mainWin != nil {
		mainWin.Invalidate()
	}
	invalidateMini()
}

func (d *desktopLyrics) show() {
	if d.win == nil {
		opts := mygo.WindowOptions{
			Title:             tr("player.desktop_lyrics"),
			Width:             desktopLyricsW,
			Height:            desktopLyricsH,
			StateKey:          "desktop-lyrics-1line",
			Frameless:         true,
			Transparent:       true,
			DisableShadow:     true,
			AlwaysOnTop:       true,
			DisableResize:     true,
			DisableMaximize:   true,
			DisableMinimize:   true,
			DisableFullScreen: true,
			SkipTaskbar:       true,
			Content:           ui.View(d.view),
		}
		// The first time, low and centered on the main display, above the
		// Dock; after, where it was left (StateKey).
		if wa := mygo.Screen.PrimaryDisplay().WorkArea; wa.Width > 0 {
			opts.Position = &mygo.Point{
				X: wa.X + (wa.Width-desktopLyricsW)/2,
				Y: wa.Y + wa.Height - desktopLyricsH - 48,
			}
		}
		d.win = mygo.NewWindow(opts)
		d.win.SetVisibleOnAllWorkspaces(true)
		d.win.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				e.PreventDefault()
				d.win.Hide()
				if mainWin != nil {
					mainWin.Invalidate()
				}
			}
		})
	}
	d.setLocked(false)
	// Without the focus: the window being typed in keeps it, and its keys
	// (Space) with it.
	d.win.ShowInactive()
}

func (d *desktopLyrics) setLocked(on bool) {
	d.locked = on
	d.win.SetIgnoreMouseEvents(on)
	d.win.Invalidate()
}

// line is what the desktop lyrics show: the line being sung, alone, and
// when the next one starts (0 for no wake).
func (d *desktopLyrics) line(c *ui.Context, snap Snapshot) (cur string, wake time.Duration) {
	if snap.Title == "" {
		return appName, 0
	}
	if snap.Ad {
		return tr("player.ad"), 0
	}
	byline := snap.Title
	if snap.Artist != "" {
		byline += " — " + snap.Artist
	}
	l := d.app.lyricsFor(c, snap)
	if l == nil || l.lyrics == nil || !l.lyrics.Synced || len(l.lyrics.Lines) == 0 {
		return byline, 0
	}
	lines := l.lyrics.Lines
	now := snap.Now() + lyricLead
	i := l.lyrics.lineAt(now)
	if i < 0 {
		// Before the first line: the song, until it starts.
		return byline, time.Duration((lines[0].At - now) * float64(time.Second))
	}
	cur = lines[i].Text
	if i+1 < len(lines) {
		wake = time.Duration((lines[i+1].At - now) * float64(time.Second))
	}
	if cur == "" {
		cur = "♪"
	}
	return cur, wake
}

func (d *desktopLyrics) view(c *ui.Context) {
	snap := d.p.Snapshot()
	s := cachedScheme(youtubeSeed, true)
	cur, wake := d.line(c, snap)
	if snap.Playing && wake > 0 {
		c.After(max(30*time.Millisecond, wake))
	}

	// The window is transparent, and so is the view: the root paints the
	// theme's background unless told not to, which showed as a white box.
	c.Root().Background(ui.Transparent)
	root := ui.Box(c).Fill().Radius(20)
	// Dragged, it takes the focus: it answers the same keys.
	playbackKeys(c, root, d.p.PlayPause, d.p)
	hovered := root.Hovered() && !d.locked
	plate := root.AnimateTo("plate", b2f(hovered), motionFade)
	if plate > 0.01 {
		root.Background(ui.RGBA(20, 18, 22, 0.55*plate))
	}
	if !d.locked {
		root.DragWindow()
	}
	shadow := ui.RGBA(0, 0, 0, 0.85)
	root.Children(func() {
		ui.Column(c).Absolute().Fill().Padding(10, 28).Justify(ui.Center).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
			// Readable on any wallpaper: white, with a dark halo.
			text(c, cur, typeStyle{size: 34, weight: 700, line: 42}, ui.RGB(255, 255, 255)).
				SingleLine().Ellipsis("…").TextShadow(0, 1, 6, shadow).TextStroke(1.2, ui.RGBA(0, 0, 0, 0.55))
		})
		// Under the pointer: lock (the mouse then goes through) and close.
		if plate > 0.01 {
			ui.Row(c).Absolute().Top(8).Right(10).Gap(2).Opacity(plate).Children(func() {
				if dockIconButton(c, s, iconLock, tr("player.lock_lyrics"), false, 28, 16).Clicked() {
					d.setLocked(true)
				}
				if dockIconButton(c, s, iconClose, tr("player.close"), false, 28, 16).Clicked() {
					d.win.Hide()
					if mainWin != nil {
						mainWin.Invalidate()
					}
				}
			})
		}
	})
}
