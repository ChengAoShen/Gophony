package app

import (
	"context"
	"fmt"
	"gophony/internal/lyrics"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The now playing view: the cover, blurred, fills the window and drifts
// slowly; the cover and the track sit on the left and the lyrics on the
// right. Synced lyrics follow the track: the line being sung is bright,
// the others dim and soft, and as a new line comes each line glides up a
// moment after the one above it, so that the lyrics ripple rather than
// jump, as Apple Music's do.

type npKey int

type lyricsLoad struct {
	lyrics  *lyrics.Lyrics
	err     error
	loading bool

	// The versions the user can pick from, fetched when they first ask:
	// auto is the one chosen for them, chosen the one picked (0 for auto,
	// else 1 + its index in versions).
	track           TrackState
	auto            *lyrics.Lyrics
	versions        []lyrics.Version
	versionsLoading bool
	versionsFailed  bool
	chosen          int
}

// lyricsFor loads the lyrics of a track once, by its title and artist,
// once they have settled: the page changes the video a moment before the
// title, and lyrics looked up then would be the last song's.
func (a *nativeApp) lyricsFor(c *ui.Context, s Snapshot) *lyricsLoad {
	key := s.MetaKey()
	if l, ok := a.lyrics[key]; ok {
		return l
	}
	if ok, wait := s.MetaSettled(); !ok {
		c.After(wait + 10*time.Millisecond)
		return &lyricsLoad{loading: true}
	}
	l := &lyricsLoad{loading: true, track: s.TrackState}
	if len(a.lyrics) > 32 {
		clear(a.lyrics)
	}
	a.lyrics[key] = l
	track := s.TrackState
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		lyr, err := lyrics.Fetch(ctx, a.api, track.lyricsTrack())
		a.update(func() {
			l.lyrics, l.auto, l.err, l.loading = lyr, lyr, err, false
			invalidateMini()
		})
	}()
	return l
}

// nowPlayingScheme is the view's scheme: the app's own, dark, over the
// cover's blurred colors.
func nowPlayingScheme(Snapshot) *scheme {
	return cachedScheme(youtubeSeed, true)
}

// nowPlayingView computes and animates the Now Playing color scheme on at.
func (a *nativeApp) nowPlayingView(c *ui.Context, at ui.Element) *scheme {
	snap := a.p.Snapshot()
	target := *nowPlayingScheme(snap)
	s := &target
	for i, r := range s.roles() {
		*r = at.AnimateColor(npKey(i), *r, motionColor)
	}
	return s
}

// backdrop is the view's background: the cover, blurred far and drifting,
// under a scrim. No Enter opacity fade on the image itself because the parent
// backdrop wrapper already animates Opacity(npT) — avoiding a t^2 lag on open.
func (a *nativeApp) backdrop(c *ui.Context, s *scheme) {
	playing := a.p.Snapshot().Playing
	// The drift moves only while the music plays, and some 30 times a
	// second: it is slow and soft, and Loop would ask for every frame the
	// display shows, paused or not.
	now := c.Now()
	if playing {
		if !a.driftAt.IsZero() {
			a.driftT += min(now.Sub(a.driftAt), 100*time.Millisecond).Seconds() / 40
		}
		c.After(33 * time.Millisecond)
	}
	a.driftAt = now
	if !playing {
		a.driftAt = time.Time{}
	}
	ui.Box(c).Absolute().Fill().Background(s.Surface).Clip().Children(func() {
		if a.backdropBmp != nil {
			t := a.driftT * 2 * math.Pi
			k := float32(1.35 + 0.1*math.Sin(t))
			ui.Box(c).Absolute().Fill().Scale(k, k).Translate(float32(30*math.Cos(t)), float32(20*math.Sin(t))).Children(func() {
				// Pre-blurred and small (blurredThumb); the light blur here
				// only smooths its upscaling.
				ui.Image(c.Key(a.backdropURL), a.backdropBmp).Absolute().Fill().Fit(ui.Cover).Blur(12)
			})
		}
		ui.Box(c).Absolute().Fill().Gradient(s.Surface.Alpha(0.45), s.Surface.Alpha(0.76), 180)
	})
}

// nowPlayingBody is the view's content, above the player bar.
func (a *nativeApp) nowPlayingBody(c *ui.Context, s *scheme) {
	snap := a.p.Snapshot()
	barH := titleBarHeight(c)
	if a.sheet == "" {
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.npComments && !a.videoMode {
				a.npComments = false
				return
			}
			a.setNowPlaying(false)
		})
	}
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyV, func() { a.setVideoMode(!a.videoMode) })
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		// Top bar: exact barH height so the centered Song/Video pill and right
		// actions sit dead-center on the macOS traffic-light horizontal axis.
		ui.Row(c).Height(barH).PaddingX(20).AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Box(c).Width(84)
			ui.Spacer(c)
			a.mediaModeToggle(c, s)
			ui.Spacer(c)
			ui.Row(c).Width(84).Gap(6).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if dockIconButton(c, s, iconOpenInNew, tr("np.open_youtube"), false, 36, 19).Disabled(snap.VideoID == "").Clicked() {
					a.p.OpenOnYouTube()
				}
				if dockIconButton(c, s, iconExpandMore, tr("np.close"), false, 36, 22).Clicked() {
					a.setNowPlaying(false)
				}
			})
		})
		pad := pick(a.videoMode, float32(20), 56)
		ui.Row(c).Grow(1).MinHeight(0).Padding(8, pad, 24, pad).Gap(48).AlignItems(ui.Stretch).Children(func() {
			if a.videoMode {
				// Video is the video alone, as large as the window allows:
				// no lyrics beside it, no title under it. The page letterboxes
				// the picture in black inside the stage.
				stage := ui.Box(c.Key("mv-stage")).Grow(1).MinWidth(0).FillHeight().Radius(shapeXL).Background(ui.RGB(0, 0, 0)).Clip()
				stage.Shadow(0, 18, 44, 0, ui.RGBA(0, 0, 0, 0.45))
				stage.Children(func() {
					live := a.playerWV != nil && !a.playerWV.IsDestroyed()
					switch {
					case live && snap.HasVideo:
						ui.WebView(c, a.playerWV).Absolute().Fill().Radius(shapeXL)
					case live:
						// No picture (yet): a song with no music video, or one
						// still switching. Show the cover, not a black frame.
						a.noVideo(c, s)
					default:
						// Preview fallback when no native WebView is attached (headless tests).
						if a.cover != nil {
							ui.Image(c, a.cover).Absolute().Fill().Fit(ui.Contain).Opacity(0.45)
						}
						ui.Column(c).Absolute().Fill().Center().Gap(8).Children(func() {
							ui.Box(c).Size(56, 56).Radius(shapeFull).Background(s.PrimaryContainer.Alpha(0.92)).Center().Children(func() {
								ui.Icon(c, iconVideo).Size(28, 28).TextColor(s.OnPrimaryContainer)
							})
							text(c, tr("np.music_video"), titleMedium, ui.RGB(255, 255, 255))
						})
					}
				})
			} else {
				// The cover and the track.
				ui.Column(c).Width(380).Shrink(1).MinWidth(240).Justify(ui.Center).Gap(24).Children(func() {
					cov := ui.Box(c).Width(380).AspectRatio(1).Shrink(1).Radius(shapeXL).Background(s.ContainerHighest).Clip()
					// The cover gently scales when pausing/playing.
					k := cov.AnimateTo("play", pick(snap.Playing, 1, 0.92), motionPanel)
					cov.Scale(k, k)
					cov.Shadow(0, 18, 44, 0, s.Primary.Alpha(0.24)).Shadow(0, 10, 28, 0, ui.RGBA(0, 0, 0, 0.42))
					cov.Children(func() {
						if a.cover != nil {
							// Parent nowPlayingBody already fades Opacity(npT) when opening;
							// avoid stacking a second Enter opacity fade on the cover.
							ui.Image(c.Key(a.coverURL), a.cover).Absolute().Fill().Fit(ui.Cover)
						} else {
							ui.Box(c).Absolute().Fill().Center().Children(func() {
								ui.Icon(c, iconMusic).Size(96, 96).TextColor(s.OnSurfaceVariant)
							})
						}
					})
					a.nowPlayingTitle(c, s, snap)
				})
				// The lyrics, with the version shown above them; or, in
				// their place, the comments.
				if a.npComments {
					a.commentsColumn(c, s, snap)
				} else {
					ui.Column(c.Key("np-lyrics")).Grow(1).MinWidth(0).Gap(4).Children(func() {
						a.lyricsVersionBar(c, s, snap)
						a.lyricsView(c, s, snap, &a.npLyrics, lyricsLarge)
					})
				}
			}
		})
	})
}

// noVideo fills the video stage when the stream has no picture: the cover,
// soft, with a spinner while the switch may still be on its way, then a
// line saying the song has no music video.
func (a *nativeApp) noVideo(c *ui.Context, s *scheme) {
	if a.backdropBmp != nil {
		ui.Image(c.Key(a.backdropURL), a.backdropBmp).Absolute().Fill().Fit(ui.Cover).Blur(12).Opacity(0.7)
	}
	if a.cover != nil {
		ui.Box(c).Absolute().Fill().Center().Children(func() {
			img := ui.Image(c.Key(a.coverURL), a.cover).Size(180, 180).Fit(ui.Cover).Radius(shapeL)
			elevation(img, 3)
		})
	}
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(20).AlignItems(ui.Center).Children(func() {
		if wait := 2*time.Second - time.Since(a.videoAt); wait > 0 {
			ui.Spinner(c).Size(22, 22).TextColor(ui.RGB(255, 255, 255))
			c.After(wait)
			return
		}
		text(c, tr("np.no_video"), labelLarge, ui.RGB(255, 255, 255).Alpha(0.85))
	})
}

func (a *nativeApp) nowPlayingTitle(c *ui.Context, s *scheme, snap Snapshot) {
	ui.Column(c).Gap(4).Children(func() {
		title := snap.Title
		if title == "" {
			title = tr("player.not_playing")
		}
		text(c, title, headlineSmall, s.OnSurface).FontWeight(600).MaxLines(2).Ellipsis("…")
		id := snap.ArtistID
		if snap.Ad {
			id = ""
		}
		a.artistLink(c, snap.Artist, titleMedium, s.OnSurfaceVariant, id, "")
	})
}

// mediaModeToggle is a translucent M3 pill switching Now Playing between Song
// (album cover) and Video (embedded 16:9 MV) without interrupting playback.
func (a *nativeApp) mediaModeToggle(c *ui.Context, s *scheme) {
	ui.Row(c).Height(36).Padding(3).Gap(2).Radius(shapeFull).Background(s.OnSurface.Alpha(0.10)).
		Border(1, s.OnSurface.Alpha(0.14)).AlignItems(ui.Center).Children(func() {
		pill := func(label string, icon *ui.SVG, on bool, fn func()) {
			b := ui.ButtonBase(c).Height(30).PaddingX(14).Gap(6).Radius(shapeFull).AlignItems(ui.Center).Justify(ui.Center).
				Label(label).FocusRing(false).Selected(on).Transition(colorTransition)
			if on {
				b.Background(s.SecondaryContainer).TextColor(s.OnSecondaryContainer)
			} else {
				b.Background(layer(b, s.OnSurface.Alpha(0), s.OnSurface)).TextColor(s.OnSurface.Alpha(0.80))
			}
			b.Children(func() {
				ui.Icon(c, icon).Size(16, 16)
				ui.Text(c, label).FontSize(labelLarge.size).FontWeight(labelLarge.weight).SingleLine()
			})
			if b.Clicked() {
				fn()
			}
		}
		pill(tr("np.song"), iconMusic, !a.videoMode, func() { a.setVideoMode(false) })
		pill(tr("np.video"), iconVideo, a.videoMode, func() { a.setVideoMode(true) })
	})
}

// lyricsPane is the state of a synced lyrics view, kept between frames:
// Now Playing has one, the mini player another.
type lyricsPane struct {
	key      string
	lyr      *lyrics.Lyrics // the lyrics laid out
	lineY    []float32      // where each line sat in the last frame
	measured bool
	tries    int // frames spent measuring the lines, to give up on
	at       int // the line lit in the last frame

	// The trackpad and the wheel scroll the lines, as in Apple Music: the
	// view rests at base, with room to scroll either way; scrolled away,
	// it stops following the song, and goes back a moment after the user
	// stops.
	scroll ui.ScrollState
	base   float32
	lastY  float32
	userAt time.Time
}

// lyricsResume is how long the lyrics stay where the user scrolled them.
const lyricsResume = 3 * time.Second

// lyricsLook is how large a lyrics view sets its lines.
type lyricsLook struct {
	line, plain, message typeStyle
	pad                  float32 // around each line
	anchor               float32 // where the sung line stays, from the top
}

var (
	lyricsLarge = lyricsLook{typeStyle{34, 700, 44, -0.2}, typeStyle{28, 700, 38, -0.2}, headlineSmall, 16, 0.32}
	lyricsSmall = lyricsLook{typeStyle{20, 700, 27, -0.1}, typeStyle{18, 700, 25, -0.1}, titleMedium, 10, 0.3}
)

func (a *nativeApp) lyricsView(c *ui.Context, s *scheme, snap Snapshot, pane *lyricsPane, look lyricsLook) {
	if snap.Title == "" || snap.Ad {
		lyricsMessage(c, s, look, tr("np.lyrics_empty"))
		return
	}
	l := a.lyricsFor(c, snap)
	switch {
	case l.loading:
		ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c).Size(36, 36).TextColor(s.Primary) })
		return
	case l.lyrics == nil:
		lyricsMessage(c, s, look, tr("np.lyrics_none"))
		return
	}
	if !l.lyrics.Synced {
		a.plainLyrics(c, s, l.lyrics, look)
		return
	}
	a.syncedLyrics(c, s, snap, l.lyrics, pane, look)
}

func lyricsMessage(c *ui.Context, s *scheme, look lyricsLook, msg string) {
	ui.Column(c).Grow(1).Justify(ui.Center).Children(func() {
		text(c, msg, look.message, s.OnSurfaceVariant).Wrap()
	})
}

func (a *nativeApp) plainLyrics(c *ui.Context, s *scheme, l *lyrics.Lyrics, look lyricsLook) {
	ui.Scroll(c.Key(fmt.Sprintf("plain:%s:%p", a.p.Snapshot().MetaKey(), l))).Grow(1).Scrollbars(false).Children(func() {
		ui.Column(c).PaddingY(48).Gap(10).Children(func() {
			for _, line := range l.Lines {
				if line.Text == "" {
					ui.Box(c).Height(20)
					continue
				}
				text(c, line.Text, look.plain, s.OnSurface.Alpha(0.85)).Wrap()
			}
			lyricsSource(c, s, l)
		})
	})
}

func lyricsSource(c *ui.Context, s *scheme, l *lyrics.Lyrics) {
	if l.Source != "" {
		text(c, tr("np.lyrics_from")+l.Source, labelLarge, s.OnSurfaceVariant).MarginTop(32)
	}
}

// lyricLead is how far ahead of the track the lines change, so that a
// line lights as it starts to be sung, the eye being slower than the ear.
const lyricLead = 0.25

func (a *nativeApp) syncedLyrics(c *ui.Context, s *scheme, snap Snapshot, l *lyrics.Lyrics, pane *lyricsPane, look lyricsLook) {
	now := snap.Now()
	cur := l.LineAt(now + lyricLead)
	key := snap.MetaKey()
	if pane.key != key || pane.lyr != l {
		pane.key, pane.lyr, pane.lineY, pane.measured, pane.tries = key, l, nil, false, 0
	}
	if len(pane.lineY) != len(l.Lines)+1 {
		pane.lineY = make([]float32, len(l.Lines)+1)
		pane.measured, pane.tries = false, 0
	}

	black := ui.RGB(0, 0, 0)
	view := ui.Box(c).Grow(1).MinHeight(0).Clip().MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.Transparent, At: 0}, {Color: black, At: 0.12}, {Color: black, At: 0.82}, {Color: ui.Transparent, At: 1},
	}})
	h := view.LayoutBounds().H
	if h == 0 {
		h = 600
	}
	hovered := view.Hovered()
	// The line being sung stays a third of the way down.
	anchor := h * look.anchor
	at := cur
	if at < 0 {
		at = 0
	}

	// Scrolled by the user: base is room enough for every line either way.
	base := float32(len(l.Lines))*look.line.line*2 + h
	sc := &pane.scroll
	if pane.base != base || sc.MaxY == 0 {
		// A new track, or not laid out yet: rest at base.
		pane.base, sc.Y, pane.lastY = base, base, base
	}
	if sc.Y != pane.lastY && !sc.Scrolling() {
		pane.userAt = c.Now()
	}
	pane.lastY = sc.Y
	away := math.Abs(float64(sc.Y-base)) > 0.5
	browsing := away && c.Now().Sub(pane.userAt) < lyricsResume
	switch {
	case browsing:
		// Hold the lines where the user put them, until they rest.
		at = pane.at
		c.After(lyricsResume - c.Now().Sub(pane.userAt) + 10*time.Millisecond)
	case away && !sc.Scrolling():
		sc.ScrollTo(0, base, motionLyrics)
	}
	// The room either way is far more than the lines need; the user scrolls
	// only as far as brings the first line, or the last, to the anchor.
	if pane.measured && len(l.Lines) > 0 {
		lo := base - pane.lineY[at]
		hi := base + pane.lineY[len(l.Lines)-1] - pane.lineY[at]
		if y := min(max(sc.Y, lo), hi); y != sc.Y {
			sc.Y, pane.lastY = y, y
		}
	}
	offset := anchor - pane.lineY[at]
	// A seek far away, or the first frame, does not ripple through every
	// line between, blurred, for a quarter second: the lines go there.
	far := pane.at-at > 6 || at-pane.at > 6
	pane.at = at

	// A pause before the first line, or a long gap between two, shows
	// three dots breathing in its place.
	gap := false
	if cur < 0 && len(l.Lines) > 0 && l.Lines[0].At > 4 {
		gap = true
	}
	if cur >= 0 && l.Lines[cur].Text == "" && cur+1 < len(l.Lines) && l.Lines[cur+1].At-l.Lines[cur].At > 4 {
		gap = true
	}

	measured := pane.measured
	anyMeasured := false
	view.Children(func() {
		scroller := ui.Scroll(c.Key("lyrics-scroll")).Absolute().Fill().Scrollbars(false).TrackScroll(sc)
		scroller.Children(func() {
			// In the flow, between room to scroll either way: a scroll
			// container does not move what is placed Absolute in it.
			ui.Box(c).Height(base)
			col := ui.Column(c).FillWidth().PaddingY(8)
			if !measured {
				// Measure layout positions silently on the first frame so lyrics
				// start directly at the active line instead of sliding from line 0.
				col.Opacity(0)
			}
			col.Children(func() {
				for i, line := range l.Lines {
					d := i - at
					// Each line follows a moment after the one above it.
					delay := time.Duration(max(0, min(d+2, 8))) * 28 * time.Millisecond
					// Keyed by track as well, so that a new song's lines do not
					// glide in from where the last song's were.
					el := ui.ButtonBase(c.Key(lyricRow{key, i})).FillWidth().Padding(look.pad*0.625, look.pad).Radius(shapeL).FocusRing(false).Label(line.Text).
						Justify(ui.Start).AlignItems(ui.Start).Transition(colorTransition)
					// As in Apple Music, the line being sung is a little larger
					// than the rest; it grows from its left edge, staying aligned.
					sc := el.AnimateTo("s", pick(i == cur, 1, 0.94), motionEffect)
					el.TransformOrigin(0, 0.5).Scale(sc, sc)
					if measured {
						anim := motionLyrics
						anim.Delay = delay
						if far {
							anim = ui.Animation{Duration: time.Millisecond}
						}
						y := el.AnimateTo("y", offset, anim)
						el.Translate(0, y)
					}
					// Where the line sits in the column, for the next frame.
					if b, cb := el.LayoutBounds(), col.LayoutBounds(); b.H > 0 {
						pane.lineY[i] = b.Y - cb.Y
						anyMeasured = true
					}
					active := i == cur
					dist := float32(math.Abs(float64(d)))
					alpha := el.AnimateTo("a", pick(active, 1, 0.32), motionEffect)
					blur := float32(0)
					if !hovered && !away && !active && dist <= 5 {
						blur = min(dist, 4) * 0.7
					}
					blur = el.AnimateTo("blur", blur, motionEffect)
					if hovered {
						el.Background(layer(el, s.OnSurface.Alpha(0), s.OnSurface))
					}
					el.Children(func() {
						if line.Text == "" {
							if active && gap {
								breathingDots(c, el, s)
							} else {
								ui.Box(c).Height(16)
							}
							return
						}
						t := text(c, line.Text, look.line, s.OnSurface.Alpha(alpha)).Wrap().TextAlign(ui.Start).FillWidth()
						if blur > 0.05 {
							t.Blur(blur)
						}
					})
					if el.Clicked() {
						a.p.Seek(line.At)
					}
				}
				ui.Box(c).Height(h * 0.6)
				lyricsSource(c, s, l)
			})
			ui.Box(c).Height(base)
		})
		if cur < 0 && gap && !away {
			dots := ui.Box(c).Absolute().Left(16).Top(anchor - 40)
			dots.Children(func() { breathingDots(c, dots, s) })
		}
	})
	if !measured {
		pane.tries++
		// Show them anyway if layout never answers, rather than ask for a
		// frame every millisecond forever.
		if anyMeasured || pane.tries > 10 {
			pane.measured = true
		}
		c.After(time.Millisecond)
		return
	}
	// Wake when the next line lights, not every 80ms: the springs carry
	// their own frames while they move.
	if snap.Playing && !snap.Buffering && cur+1 < len(l.Lines) {
		wait := l.Lines[cur+1].At - (now + lyricLead)
		c.After(max(16*time.Millisecond, min(time.Second, time.Duration(wait*float64(time.Second))+5*time.Millisecond)))
	}
}

// lyricRow keys a lyric line: its track and its place.
type lyricRow struct {
	track string
	line  int
}

// pick is a if cond, else b.
func pick(cond bool, a, b float32) float32 {
	if cond {
		return a
	}
	return b
}

// breathingDots are three dots that swell in turn, during a pause.
func breathingDots(c *ui.Context, at ui.Element, s *scheme) {
	// On the clock at 60 frames a second; Loop would ask for all 120.
	const period = 2400 * time.Millisecond
	phase := float64(c.Now().UnixNano()%int64(period)) / float64(period)
	c.After(16 * time.Millisecond)
	ui.Row(c).Gap(10).Height(28).AlignItems(ui.Center).Children(func() {
		for k := range 3 {
			v := 0.5 + 0.5*math.Sin((phase-float64(k)*0.15)*2*math.Pi)
			d := float32(10 + 6*v)
			ui.Box(c).Size(d, d).Radius(d / 2).Background(s.OnSurface.Alpha(float32(0.35 + 0.55*v)))
		}
	})
}
