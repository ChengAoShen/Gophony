package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The player bar, across the bottom of the window: the track, the
// controls, the progress and the dock of panels.

// ---- player bar -----------------------------------------------------------

func (a *nativeApp) playerBar(c *ui.Context, s *scheme) {
	snap := a.p.Snapshot()
	has := snap.Title != ""
	// A floating card: the content scrolls on under it.
	card := ui.Row(c).Fill().Padding(0, 12, 0, 10).Gap(14).AlignItems(ui.Center).Radius(20).
		Background(s.ContainerHigh.Alpha(0.96)).Border(1, s.OutlineVariant.Alpha(0.4))
	if s.Dark {
		card.Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.45)).Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.3))
	} else {
		card.Shadow(0, 10, 28, 0, ui.RGBA(0, 0, 0, 0.12)).Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.06))
	}
	// In a narrow window the times give their room to the progress bar.
	compact := card.LayoutBounds().W > 0 && card.LayoutBounds().W < 720
	card.Children(func() {
		// Left: cover, track and the Like button hugging the title.
		ui.Row(c).Width(280).Shrink(1).MinWidth(120).Gap(2).AlignItems(ui.Center).Children(func() {
			open := ui.ButtonBase(c).Shrink(1).MinWidth(0).Gap(10).Padding(4).Margin(-4).Radius(shapeM).AlignItems(ui.Center).
				FocusRing(false).Label(tr("player.now_playing")).Disabled(!has).Transition(colorTransition)
			open.Background(layer(open, s.OnSurface.Alpha(0), s.OnSurface))
			if open.Clicked() {
				a.setNowPlaying(!a.nowPlaying)
			}
			hint := open.AnimateTo("hint", pick(has && open.Hovered(), 1, 0), motionFast)
			open.Children(func() {
				art := ui.Box(c).Size(44, 44).Radius(9).Background(s.ContainerHighest).Clip().Center()
				if has {
					elevation(art, 2)
				}
				art.Children(func() {
					if has && a.cover != nil && a.coverURL == snap.Artwork {
						ui.Image(c.Key(snap.Artwork), a.cover).Size(44, 44).Fit(ui.Cover).Transition(fadeTransition)
					} else if has && snap.Artwork != "" {
						netimage.Image(c.Key(snap.Artwork), snap.Artwork, netimage.Options{MaxSide: 144}).Size(44, 44).Fit(ui.Cover).Transition(fadeTransition)
					} else {
						ui.Icon(c, iconMusic).Size(20, 20).TextColor(s.OnSurfaceVariant)
					}
					// Under the pointer, two chevrons say the cover opens
					// Now Playing (or, pointing down, closes it).
					if hint > 0.01 {
						ui.Box(c).Absolute().Fill().Center().Background(ui.RGBA(0, 0, 0, 0.42*hint)).Children(func() {
							ui.Icon(c, iconDoubleUp).Size(22, 22).TextColor(ui.RGB(255, 255, 255).Alpha(hint)).
								Rotate(pick(a.nowPlaying, float32(180), 0))
						})
					}
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					title, artist := snap.Title, snap.Artist
					switch {
					case !has:
						title, artist = tr("player.not_playing"), tr("player.pick_something")
					case snap.Ad:
						title, artist = tr("player.ad"), "YouTube Music"
					}
					text(c, title, titleSmall, s.OnSurface).FontWeight(600).SingleLine().Ellipsis("…")
					if has && !snap.Ad {
						a.artistLink(c, artist, bodySmall, s.OnSurfaceVariant, snap.ArtistID, "")
					} else {
						text(c, artist, bodySmall, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
					}
				})
			})
			heart := iconHeart
			if snap.Liked() {
				heart = iconHeartOn
			}
			hb := dockIconButton(c, s, heart, tr("player.like"), snap.Liked(), 32, 18).Disabled(!has)
			sc := hb.AnimateTo("pop", pick(snap.Liked(), 1.08, 1), motionFast)
			hb.Scale(sc, sc)
			if hb.Clicked() {
				a.p.ToggleLike()
			}
		})

		// Center, on one line: the transport, then the progress.
		ui.Row(c).Grow(1).MinWidth(200).MaxWidth(640).Gap(4).AlignItems(ui.Center).Children(func() {
			if dockIconButton(c, s, iconPrevious, tr("player.previous"), false, 34, 20).Disabled(!has).Clicked() {
				a.p.Previous()
			}
			if playButton(c, s, snap.Playing, 36).Disabled(!has).Clicked() {
				a.p.PlayPause()
			}
			if dockIconButton(c, s, iconNext, tr("player.next"), false, 34, 20).Disabled(!has).Clicked() {
				a.p.Next()
			}
			ui.Box(c).Grow(1).MinWidth(0).MarginLeft(6).Children(func() { a.progress(c, s, snap, !compact) })
		})

		// Right: the volume, its slider tucked away until the pointer
		// comes to it, and the utilities.
		ui.Row(c).Shrink(0).Gap(2).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if time.Since(a.volumeSet) > 1500*time.Millisecond {
				a.volume = float64(snap.Volume)
			}
			vol := iconVolume
			if a.volume == 0 || snap.Muted {
				vol = iconVolumeOff
			}
			// The slider opens upward, over what is above the bar, so that
			// it takes no room in the bar: a narrow window keeps every button.
			vg := ui.Box(c.Key("volume-group")).Size(32, 32)
			// Open under the pointer (the icon or the slider), and a moment
			// after a change, so that a drag that strays off it holds it.
			open := vg.Hovered() || time.Since(a.volumeSet) < 700*time.Millisecond
			t := vg.AnimateTo("open", b2f(open), motionFast)
			vg.Children(func() {
				if dockIconButton(c, s, vol, tr("player.mute"), false, 32, 18).Clicked() {
					if a.volume > 0 {
						a.unmuted, a.volume = a.volume, 0
					} else {
						a.volume = max(a.unmuted, 30)
					}
					a.volumeSet = time.Now()
					a.p.SetVolume(int(a.volume))
				}
				if t > 0.01 {
					// A pill above the icon, with the bar's surface and a
					// shadow; it grows up out of the icon.
					pop := ui.Column(c.Key("volume-pop")).Absolute().Left(-6).Bottom(32).Width(44).Height(156).
						PaddingTop(14).PaddingBottom(18).AlignItems(ui.Center).
						IgnoreInput(!open).TransformOrigin(0.5, 1).Scale(0.9+0.1*t, 0.9+0.1*t).Opacity(t)
					pop.Children(func() {
						plate := ui.Column(c).Fill().Radius(shapeFull).Background(s.ContainerHigh).
							Border(1, s.OutlineVariant.Alpha(0.4)).Padding(10, 0).AlignItems(ui.Center)
						plate.Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, pick(s.Dark, float32(0.45), 0.14)))
						plate.Children(func() {
							if m3VSlider(c.Key("volume"), s, &a.volume, 0, 100, tr("player.volume")).Grow(1).Changed() {
								a.volumeSet = time.Now()
								a.p.SetVolume(int(math.Round(a.volume)))
							}
						})
					})
				}
			})
			if open {
				c.After(200 * time.Millisecond)
			}
			ui.Box(c).Width(1).Height(20).Margin(0, 6).Background(s.OutlineVariant.Alpha(0.6))
			if dockIconButton(c, s, iconLyrics, tr("player.lyrics"), a.nowPlaying, 32, 18).Disabled(!has && !a.nowPlaying).Clicked() {
				a.setNowPlaying(!a.nowPlaying)
			}
			// The popovers open over whatever shows, Now Playing included.
			if dockIconButton(c, s, iconQueue, tr("player.up_next"), a.sheet == "queue", 32, 18).Clicked() {
				a.toggleSheet("queue")
			}
			if dockIconButton(c, s, iconDesktopLyrics, tr("player.desktop_lyrics"), desktopLyricsShown(), 32, 18).Clicked() {
				toggleDesktopLyrics()
			}
			if dockIconButton(c, s, iconTune, tr("player.equalizer"), a.sheet == "eq", 32, 18).Clicked() {
				a.toggleSheet("eq")
			}
			if dockIconButton(c, s, iconMini, tr("player.mini_player"), false, 32, 18).Clicked() {
				toggleMini()
			}
		})
	})
	if snap.Playing && !a.scrubbing {
		c.After(progressTick(snap))
	}
}

// progressTick is how long until the progress bar next needs drawing: when
// the time shown turns to its next second, or the handle moves a pixel
// along a bar some 480dp wide, whichever comes first. A frame every 150ms,
// as before, rebuilt the whole window seven times a second for a bar that
// moves a pixel every half second.
func progressTick(snap Snapshot) time.Duration {
	now := snap.Now()
	next := (math.Floor(now) + 1 - now) + 0.01
	if snap.Duration > 0 {
		next = min(next, snap.Duration/480)
	}
	return time.Duration(max(50*time.Millisecond, min(time.Second, time.Duration(next*float64(time.Second)))))
}

// syncCover turns a new cover into the bitmaps the views draw: the cover,
// and a small blurred copy for Now Playing's backdrop.
func (a *nativeApp) syncCover(snap Snapshot) {
	if snap.ArtImage == nil || snap.Artwork == a.coverURL {
		return
	}
	a.cover, a.coverURL = ui.NewBitmap(snap.ArtImage), snap.Artwork
	a.backdropBmp, a.backdropURL = ui.NewBitmap(blurredThumb(snap.ArtImage)), snap.Artwork
}

// dockIconButton is a compact, crisp circular icon button for the player bar
// and its grouped utility pill dock.
func dockIconButton(c *ui.Context, s *scheme, icon *ui.SVG, label string, on bool, size, iconSize float32) ui.Element {
	b := ui.ButtonBase(c).Size(size, size).Radius(shapeFull).Label(label).Tooltip(label).FocusRing(false).
		Justify(ui.Center).AlignItems(ui.Center).TextColor(s.OnSurfaceVariant).Transition(colorTransition)
	// On (liked, a panel open, the sidebar shown), only the icon takes the
	// primary color, as Apple Music tints its toggles: a filled circle
	// that stays on reads as a stuck ring. The state layer still shows
	// under the pointer and while pressed.
	switch {
	case b.IsDisabled():
		b.TextColor(s.OnSurface.Alpha(0.32))
	case on:
		b.TextColor(s.Primary).Background(layer(b, s.Primary.Alpha(0), s.Primary))
	default:
		b.Background(layer(b, s.OnSurfaceVariant.Alpha(0), s.OnSurfaceVariant))
	}
	b.Children(func() { ui.Icon(c, icon).Size(iconSize, iconSize) })
	return b
}

func (a *nativeApp) toggleSheet(name string) {
	if a.sheet == name {
		a.sheet = ""
		return
	}
	a.sheet = name
	if name == "queue" {
		a.refreshQueue()
	}
}

// playButton is the play/pause button: a filled icon button whose shape
// morphs, as M3 Expressive's do, round while paused and a rounded square
// while playing.
func playButton(c *ui.Context, s *scheme, playing bool, size float32) ui.Element {
	icon, label := iconPlay, tr("player.play")
	if playing {
		icon, label = iconPause, tr("player.pause")
	}
	b := ui.ButtonBase(c).Size(size, size).Label(label).Tooltip(label).FocusRing(false).Justify(ui.Center).AlignItems(ui.Center).
		Transition(ui.ElementTransition{Duration: durFast, Ease: easeStandard, Colors: true, Shadows: true})
	targetR := size / 2
	if playing {
		targetR = size * 0.3
	}
	if b.Pressed() {
		targetR = size * 0.25
	}
	r := b.AnimateTo("shape", targetR, motionPanel)
	b.Radius(r)
	if b.IsDisabled() {
		b.Background(s.OnSurface.Alpha(0.12)).TextColor(s.OnSurface.Alpha(0.38))
	} else {
		b.Background(layer(b, s.Primary, s.OnPrimary)).TextColor(s.OnPrimary)
		if b.Hovered() {
			elevation(b, 1)
		}
	}
	b.Children(func() { ui.Icon(c, icon).Size(size/2, size/2) })
	return b
}

func (a *nativeApp) progress(c *ui.Context, s *scheme, snap Snapshot, times bool) {
	if !a.scrubbing {
		a.scrub = snap.Now()
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		if times {
			text(c, formatTime(a.scrub), labelSmall, s.OnSurfaceVariant).FontFeatures("tnum").Width(38).TextAlign(ui.End)
		}
		sl := m3Slider(c.Key("seek"), s, &a.scrub, 0, max(snap.Duration, 1), tr("player.position"), 10).Grow(1).
			Disabled(snap.Duration <= 0)
		if sl.Changed() {
			a.scrubbing = true
			target := a.scrub
			if a.scrubTimer != nil {
				a.scrubTimer.Stop()
			}
			// Seek once the handle rests, not on every pixel of a drag.
			a.scrubTimer = time.AfterFunc(180*time.Millisecond, func() {
				a.p.Seek(target)
				a.win.Update(func() { a.scrubbing = false })
			})
		}
		if !times {
			return
		}
		remain := formatTime(snap.Duration)
		if snap.Duration <= 0 {
			remain = "--:--"
		}
		text(c, remain, labelSmall, s.OnSurfaceVariant).FontFeatures("tnum").Width(40)
	})
}
