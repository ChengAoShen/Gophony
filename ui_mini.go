package main

import (
	"gophony/internal/config"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// miniPlayer is a small floating window of native UI: the cover, the
// track, a progress bar to seek and the controls. MyGo draws it on the
// GPU, so it opens at once and costs nearly nothing while music plays.
// Its state lives on the main thread.
type miniPlayer struct {
	p   *Player
	st  *config.Store
	win *mygo.Window
	app *nativeApp // for the lyrics and the queue it shares

	// panel is what the window shows below the player, as Apple Music's
	// MiniPlayer opens: "lyrics", "queue" or nothing.
	panel string
	lyr   lyricsPane

	cover    *ui.Bitmap
	coverURL string

	scrub     float64
	scrubbing bool
	seekTimer *time.Timer
}

func newMiniPlayer(p *Player, st *config.Store) *miniPlayer {
	m := &miniPlayer{p: p, st: st}
	p.OnChange(func(Change) {
		mygo.RunOnMain(func() {
			if m.win != nil && m.win.IsVisible() {
				m.win.Invalidate()
			}
		})
	})
	return m
}

// The mini player's height, and that of the panel it opens below.
const (
	miniHeight  = 152
	miniPanel   = 380
	miniWidth   = 440
	panelLyrics = "lyrics"
	panelQueue  = "queue"
)

// setPanel opens a panel below the player, or closes it when it is the
// one open, growing or shrinking the window to fit.
func (m *miniPlayer) setPanel(p string) {
	if m.panel == p {
		p = ""
	}
	m.panel = p
	if p == panelQueue && m.app != nil {
		m.app.refreshQueue()
	}
	if m.win != nil {
		h := miniHeight
		if p != "" {
			h += miniPanel
		}
		m.win.SetSize(miniWidth, h)
	}
}

// close closes the mini player. With the main window not open, nothing of
// the app would show, so it quits, as closing its only window does.
// close leaves the mini player for the full window: the mini player is a
// way of showing the app, not a thing to close on its own.
func (m *miniPlayer) close() {
	m.win.Hide()
	showMain()
}

// invalidateMini redraws the mini player, for what the main window loads
// that it shows too (lyrics, the queue).
func invalidateMini() {
	if mini != nil && mini.win != nil && mini.win.IsVisible() {
		mini.win.Invalidate()
	}
	if desktopLyricsShown() {
		dlyrics.win.Invalidate()
	}
}

func (m *miniPlayer) show() {
	if m.win == nil {
		m.win = mygo.NewWindow(mygo.WindowOptions{
			Title:             tr("mini.title"),
			Width:             miniWidth,
			Height:            miniHeight,
			StateKey:          "mini",
			Frameless:         true,
			CornerRadius:      shapeXL,
			BackgroundColor:   "#1d1b1e",
			AlwaysOnTop:       m.st.Get().MiniPlayerOnTop,
			DisableResize:     true,
			DisableMaximize:   true,
			DisableFullScreen: true,
			Content:           ui.View(m.view),
		})
		m.win.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				e.PreventDefault()
				m.close()
			}
		})
	}
	m.win.SetAlwaysOnTop(m.st.Get().MiniPlayerOnTop)
	// The saved size may be of a panel open last time.
	h := miniHeight
	if m.panel != "" {
		h += miniPanel
	}
	m.win.SetSize(miniWidth, h)
	m.win.Show()
	m.win.Focus()
}

func (m *miniPlayer) setOnTop(on bool) {
	if m.win != nil {
		m.win.SetAlwaysOnTop(on)
	}
}

// miniScheme is the mini player's scheme: the app's own, dark.
func (m *miniPlayer) miniScheme(Snapshot) *scheme {
	return cachedScheme(youtubeSeed, true)
}

func (m *miniPlayer) view(c *ui.Context) {
	snap := m.p.Snapshot()
	has := snap.Title != ""

	// Keys: Space plays or pauses, the arrows seek (playbackKeys, below);
	// Escape closes the panel, or goes back to the main window; Command-W
	// closes.
	c.OnShortcut(ui.Cmd, ui.KeyRight, m.p.Next)
	c.OnShortcut(ui.Cmd, ui.KeyLeft, m.p.Previous)
	c.OnShortcut(0, ui.KeyEscape, func() {
		if m.panel != "" {
			m.setPanel(m.panel)
		} else {
			toggleMini()
		}
	})
	c.OnShortcut(ui.Cmd, ui.KeyW, m.close)

	if snap.ArtImage != nil && snap.Artwork != m.coverURL {
		m.cover, m.coverURL = ui.NewBitmap(snap.ArtImage), snap.Artwork
	} else if snap.ArtImage == nil && !has {
		m.cover, m.coverURL = nil, ""
	}

	root := ui.Column(c).Fill().DragWindow()
	playbackKeys(c, root, m.p.PlayPause, m.p)
	target := *m.miniScheme(snap)
	s := &target
	for i, r := range s.roles() {
		*r = root.AnimateColor(roleKey(i), *r, motionColor)
	}
	// The container high of the cover's scheme, washed with its primary
	// container from the left, as a media card.
	root.Gradient(s.PrimaryContainer.Mix(s.ContainerHigh, 0.35), s.ContainerHigh, 90)
	hovered := root.Hovered()

	root.Children(func() {
		ui.Row(c).Height(miniHeight).Shrink(0).Padding(16).Gap(16).AlignItems(ui.Center).Children(func() {
			m.coverView(c, s, snap)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
				m.header(c, s, snap, has, hovered)
				ui.Spacer(c)
				m.progress(c, s, snap, has)
				m.controls(c, s, snap, has)
			})
		})
		if m.panel != "" && m.app != nil {
			ui.Box(c).Height(1).Margin(0, 16).Background(s.OnSurface.Alpha(0.12))
			ui.Column(c.Key("panel:"+m.panel)).Grow(1).MinHeight(0).Padding(4, 8, 8, 8).Children(func() {
				switch m.panel {
				case panelLyrics:
					m.app.lyricsView(c, s, snap, &m.lyr, lyricsSmall)
				case panelQueue:
					m.app.queueList(c, s)
				}
			})
		}
	})

	if snap.Playing && !m.scrubbing {
		c.After(progressTick(snap))
	}
}

func (m *miniPlayer) coverView(c *ui.Context, s *scheme, snap Snapshot) {
	const size = 112
	box := ui.Box(c).Size(size, size).Radius(shapeL).Background(s.ContainerHighest).Clip().Center()
	if m.cover != nil {
		elevation(box, 2)
		box.Children(func() {
			ui.Image(c.Key(m.coverURL), m.cover).Absolute().Fill().Fit(ui.Cover).Label(snap.Album).Transition(fadeTransition)
		})
		return
	}
	box.Children(func() {
		ui.Icon(c, iconMusic).Size(40, 40).TextColor(s.OnSurfaceVariant)
	})
}

func (m *miniPlayer) header(c *ui.Context, s *scheme, snap Snapshot, has, hovered bool) {
	ui.Row(c).Gap(4).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).PaddingTop(2).Children(func() {
			title, artist := snap.Title, snap.Artist
			switch {
			case !has:
				title, artist = tr("player.not_playing"), tr("player.pick_mini")
			case snap.Ad:
				title, artist = tr("player.ad"), "YouTube Music"
			}
			// The heart sits right after the title, as in the player bar.
			ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
				text(c, title, titleSmall, s.OnSurface).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
				if has && !snap.Ad {
					heart := iconHeart
					if snap.Liked() {
						heart = iconHeartOn
					}
					if dockIconButton(c, s, heart, tr("player.like"), snap.Liked(), 24, 15).Clicked() {
						m.p.ToggleLike()
					}
				}
			})
			text(c, artist, bodyMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
		})
		// Window buttons, always shown: keep on top, and back to the full
		// window. No close: leaving the mini player is going back.
		ui.Row(c).Gap(0).Children(func() {
			onTop := m.st.Get().MiniPlayerOnTop
			if toggleIconButton(c, s, iconPin, tr("player.keep_on_top"), onTop).Size(32, 32).Clicked() {
				applySettings(m.st.Change(func(x *config.Settings) { x.MiniPlayerOnTop = !x.MiniPlayerOnTop }))
			}
			// No close button: back to the main window is the way out.
			if iconButton(c, s, iconExpand, tr("player.open_app")).Size(32, 32).Clicked() {
				m.close()
			}
		})
	})
}

func (m *miniPlayer) progress(c *ui.Context, s *scheme, snap Snapshot, has bool) {
	if !m.scrubbing {
		m.scrub = snap.Now()
	}
	var sl ui.Element
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		text(c, formatTime(m.scrub), labelSmall, s.OnSurfaceVariant).FontFeatures("tnum").Width(34)
		sl = m3Slider(c.Key("seek"), s, &m.scrub, 0, max(snap.Duration, 1), tr("player.position"), 10).Height(22).Grow(1).
			Disabled(!has || snap.Duration <= 0)
		remain := "-" + formatTime(snap.Duration-m.scrub)
		if snap.Duration <= 0 {
			remain = "--:--"
		}
		text(c, remain, labelSmall, s.OnSurfaceVariant).FontFeatures("tnum").Width(38).TextAlign(ui.End)
	})
	if sl.Changed() {
		m.scrubbing = true
		target := m.scrub
		if m.seekTimer != nil {
			m.seekTimer.Stop()
		}
		// Seek once the handle rests, not on every pixel of a drag.
		m.seekTimer = time.AfterFunc(180*time.Millisecond, func() {
			m.p.Seek(target)
			mygo.RunOnMain(func() {
				m.scrubbing = false
				if m.win != nil {
					m.win.Invalidate()
				}
			})
		})
	}
}

func (m *miniPlayer) controls(c *ui.Context, s *scheme, snap Snapshot, has bool) {
	ui.Row(c).Gap(4).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		// Lyrics and Up Next open below, as in Apple Music's MiniPlayer.
		if dockIconButton(c, s, iconLyrics, tr("player.lyrics"), m.panel == panelLyrics, 36, 20).Disabled(!has).Clicked() {
			m.setPanel(panelLyrics)
		}
		ui.Box(c).Width(4)
		if iconButton(c, s, iconPrevious, tr("player.previous")).Disabled(!has).Clicked() {
			m.p.Previous()
		}
		if playButton(c, s, snap.Playing, 44).Disabled(!has).Clicked() {
			m.p.PlayPause()
		}
		if iconButton(c, s, iconNext, tr("player.next")).Disabled(!has).Clicked() {
			m.p.Next()
		}
		ui.Box(c).Width(4)
		if dockIconButton(c, s, iconQueue, tr("player.up_next"), m.panel == panelQueue, 36, 20).Clicked() {
			m.setPanel(panelQueue)
		}
	})
}
