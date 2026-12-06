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
	color := lyricsColor(settings.Get().LyricsColor, snap)
	root.Children(func() {
		ui.Column(c).Absolute().Fill().Padding(10, 28).Justify(ui.Center).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
			// Readable on any wallpaper: white, with a dark halo.
			text(c, cur, typeStyle{size: 34, weight: 700, line: 42}, color).
				SingleLine().Ellipsis("…").TextShadow(0, 1, 6, shadow).TextStroke(1.2, ui.RGBA(0, 0, 0, 0.55))
		})
		// Under the pointer: the colors, lock (the mouse then goes
		// through) and close.
		if plate > 0.01 {
			lyricsColorPicker(c, snap, plate)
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

// lyricsColors are the colors the desktop lyrics come in: light enough to
// read on a dark halo over any wallpaper.
var lyricsColors = []struct {
	ID    string
	Color ui.Color
}{
	{"white", ui.RGB(255, 255, 255)},
	{"song", ui.Color{}}, // the cover's, lightened
	{"pink", ui.Hex("#FF8FA3")},
	{"yellow", ui.Hex("#FFE066")},
	{"cyan", ui.Hex("#7FE7F2")},
	{"green", ui.Hex("#9BF08C")},
}

// lyricsColor is the color of id, for the song of snap.
func lyricsColor(id string, snap Snapshot) ui.Color {
	if id == "song" {
		seed := youtubeSeed
		if snap.HasSeed {
			seed = ui.RGB(snap.ArtSeed[0], snap.ArtSeed[1], snap.ArtSeed[2])
		}
		// The dark scheme's primary: the cover's hue, light.
		return cachedScheme(seed, true).Primary
	}
	for _, c := range lyricsColors {
		if c.ID == id && id != "song" {
			return c.Color
		}
	}
	return lyricsColors[0].Color
}

// lyricsColorPicker is a dot for each color, at the top left of the
// plate: a click colors the lyrics.
func lyricsColorPicker(c *ui.Context, snap Snapshot, plate float32) {
	cur := settings.Get().LyricsColor
	if cur == "" {
		cur = "white"
	}
	ui.Row(c).Absolute().Top(12).Left(14).Gap(6).Opacity(plate).Children(func() {
		for _, lc := range lyricsColors {
			on := lc.ID == cur
			dot := ui.ButtonBase(c.Key("color-"+lc.ID)).Size(20, 20).Radius(10).
				Justify(ui.Center).AlignItems(ui.Center).Label(tr("lyrics.color_" + lc.ID)).FocusRing(false)
			if on {
				dot.Border(2, ui.RGBA(255, 255, 255, 0.9))
			} else if dot.Hovered() {
				dot.Border(2, ui.RGBA(255, 255, 255, 0.45))
			}
			id := lc.ID
			dot.Children(func() {
				ui.Box(c).Size(12, 12).Radius(6).Background(lyricsColor(id, snap))
			})
			if dot.Clicked() {
				settings.Change(func(s *Settings) { s.LyricsColor = id })
			}
		}
	})
}
