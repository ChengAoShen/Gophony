package app

import (
	"gophony/internal/ytm"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The items of a page: cards, the top result, and songs.

// card is a cover with its title: at rest only the cover shows; under the
// pointer the card's state layer, the cover's elevation and a play button
// rise, over M3's short and medium durations.
func (a *nativeApp) card(c *ui.Context, s *scheme, it ytm.Item, size float32) {
	w, h := size, size
	if it.Wide {
		w = size * 16 / 9
	}
	card := ui.Column(c).Width(w + 24).Padding(12).Gap(12).Radius(shapeL).Cursor(ui.CursorPointer).Label(it.Title).
		Transition(colorTransition)
	hovered := card.Hovered()
	if hovered && it.BrowseID != "" {
		// The card under the pointer is the one a click opens: its cover
		// takes the Match a frame before, so that it has one to fly from.
		a.heroID = it.BrowseID
	}
	card.Background(layer(card, s.paneColor(), s.OnSurface))
	card.Children(func() {
		ui.Box(c).Size(w, h).Children(func() {
			trn := ui.ElementTransition{Duration: durNav, Ease: easeStandard, Shadows: true}
			if it.BrowseID != "" && it.BrowseID == a.heroID {
				trn.Match = hero{it.BrowseID}
				trn.Fly = true
				trn.ScaleContent = true
			}
			img := netimage.Image(c, it.Thumb, netimage.Options{MaxSide: int(2 * max(w, h))}).Size(w, h).Transition(trn)
			if it.Round {
				img.Radius(h / 2)
			} else {
				img.Radius(shapeM)
			}
			if hovered {
				elevation(img, 2)
			}
			if it.Play != "" {
				k := card.AnimateTo("play", b2f(hovered), motionFast)
				if k > 0.01 {
					sc := 0.90 + 0.10*k
					pb := ui.ButtonBase(c).Absolute().Right(8).Bottom(8).Size(44, 44).Radius(shapeL).
						Justify(ui.Center).AlignItems(ui.Center).Label(tr("player.play")+" "+it.Title).FocusRing(false).
						Opacity(k).Scale(sc, sc).Translate(0, 6*(1-k))
					pb.Background(layer(pb, s.Primary, s.OnPrimary)).TextColor(s.OnPrimary)
					elevation(pb, 3)
					pb.Children(func() { ui.Icon(c, iconPlay).Size(22, 22) })
					if pb.Clicked() {
						a.play(it.Play)
						return
					}
				}
			}
		})
		align := ui.Start
		if it.Round {
			align = ui.Center
		}
		ui.Column(c).Gap(2).Children(func() {
			text(c, it.Title, titleSmall, s.OnSurface).MaxLines(1).Ellipsis("…").TextAlign(align).FillWidth()
			text(c, it.Subtitle, bodyMedium, s.OnSurfaceVariant).MaxLines(2).Ellipsis("…").TextAlign(align).FillWidth()
		})
	})
	if card.Clicked() {
		a.openItem(it)
	}
}

// topResult is the search's top result, as an M3 filled card.
func (a *nativeApp) topResult(c *ui.Context, s *scheme, it ytm.Item) {
	box := ui.Row(c).Margin(0, pagePad, 8, pagePad).Padding(16).Gap(20).Radius(shapeXL).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).MaxWidth(600).Transition(colorTransition)
	box.Background(layer(box, s.ContainerHighest, s.OnSurface))
	if box.Hovered() && it.BrowseID != "" {
		a.heroID = it.BrowseID
	}
	box.Children(func() {
		img := netimage.Image(c, it.Thumb, netimage.Options{MaxSide: 224}).Size(112, 112)
		if it.BrowseID != "" && it.BrowseID == a.heroID {
			img.Transition(ui.ElementTransition{Duration: durNav, Ease: easeStandard, Match: hero{it.BrowseID}, Fly: true, ScaleContent: true})
		}
		if it.Round {
			img.Radius(56)
		} else {
			img.Radius(shapeL)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			text(c, it.Title, headlineSmall, s.OnSurface).SingleLine().Ellipsis("…")
			text(c, it.Subtitle, bodyMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
		})
		if it.Play != "" {
			if playButton(c, s, false, 56).Clicked() {
				a.play(it.Play)
				return
			}
		}
	})
	if box.Clicked() {
		a.openItem(it)
	}
}

// track is a song's row: an M3 list item, its state layer under the
// pointer, the playing one in the secondary container.
func (a *nativeApp) track(c *ui.Context, s *scheme, it ytm.Item, i int, album bool) {
	cur := a.p.Snapshot()
	waiting := a.pending(it.VideoID, cur)
	playing := it.VideoID != "" && it.VideoID == cur.VideoID || waiting
	r := ui.Row(c).Margin(0, pagePad-16).Padding(8, 16).Gap(16).Radius(shapeM).AlignItems(ui.Center).Height(64).
		Cursor(ui.CursorPointer).Transition(colorTransition)
	if album {
		r.Height(56)
	}
	if playing {
		r.Background(layer(r, s.SecondaryContainer, s.OnSecondaryContainer))
	} else {
		r.Background(layer(r, s.paneColor(), s.OnSurface))
	}
	hovered := r.Hovered()
	titleColor := s.OnSurface
	if playing {
		titleColor = s.OnSecondaryContainer
	}
	r.Children(func() {
		if album {
			lead := ui.Box(c).Width(24).Center()
			lead.Children(func() {
				switch {
				case waiting:
					ui.Spinner(c).Size(18, 18).TextColor(s.Primary)
				case playing && cur.Playing:
					equalizer(c, lead, s.Primary)
				case hovered:
					ui.Icon(c, iconPlay).Size(24, 24).TextColor(s.OnSurface)
				default:
					text(c, itoa(i+1), bodyMedium, s.OnSurfaceVariant).FontFeatures("tnum")
				}
			})
		} else {
			ovAlpha := r.AnimateTo("ov", b2f(hovered || playing), motionFade)
			ui.Box(c).Size(48, 48).Children(func() {
				// An artist's picture is a circle, and opens the artist.
				radius := float32(shapeS)
				if it.Round {
					radius = 24
				}
				netimage.Image(c, it.Thumb, netimage.Options{MaxSide: 96}).Size(48, 48).Radius(radius)
				if ovAlpha > 0.01 && !it.Opens() {
					ov := ui.Box(c).Absolute().Fill().Radius(radius).Background(s.Scrim.Alpha(0.4 * ovAlpha)).Opacity(ovAlpha).Center()
					ov.Children(func() {
						switch {
						case waiting:
							ui.Spinner(c).Size(20, 20).TextColor(ui.RGB(255, 255, 255))
						case playing && cur.Playing:
							equalizer(c, ov, ui.RGB(255, 255, 255))
						default:
							ui.Icon(c, iconPlay).Size(24, 24).TextColor(ui.RGB(255, 255, 255))
						}
					})
				}
			})
		}
		cols := it.Columns
		ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(2).Children(func() {
			text(c, it.Title, bodyLarge, titleColor).SingleLine().Ellipsis("…").FillWidth()
			if !album && len(cols) > 0 {
				text(c, cols[0], bodyMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…").FillWidth()
			}
		})
		if !album {
			albumName := ""
			if len(cols) > 1 {
				albumName = cols[len(cols)-1]
			}
			text(c, albumName, bodyMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…").Grow(2).Basis(0).MinWidth(0)
		}
		text(c, it.Duration, bodyMedium, s.OnSurfaceVariant).FontFeatures("tnum").Width(48).TextAlign(ui.End)
		if it.VideoID != "" {
			// The song's menu, under the pointer: its "…" shows on hover.
			more := dockIconButton(c, s, iconMore, tr("song.more"), false, 32, 20)
			more.Opacity(r.AnimateTo("more", b2f(hovered), motionFade))
			more.PopoverMenuButton(func(m *ui.Menu) { a.songMenu(m, it) })
		}
	})
	if it.VideoID != "" {
		r.ContextMenu(func(m *ui.Menu) { a.songMenu(m, it) })
	}
	a.reorderable(r, s, it, i)
	if r.Clicked() {
		a.openItem(it)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}

// songGrid shows a shelf of songs as columns of four list items that
// scroll sideways.
func (a *nativeApp) songGrid(c *ui.Context, s *scheme, sec ytm.Section) {
	cur := a.p.Snapshot()
	const perCol = 4
	fadedShelf(c, s, shelfKey("grid", sec), func() {
		ui.Row(c).Gap(8).Padding(0, pagePad+16, 0, pagePad-12).Children(func() {
			for start := 0; start < len(sec.Items); start += perCol {
				ui.Column(c).Width(340).Children(func() {
					for _, it := range sec.Items[start:min(start+perCol, len(sec.Items))] {
						waiting := a.pending(it.VideoID, cur)
						playing := it.VideoID != "" && it.VideoID == cur.VideoID || waiting
						r := ui.Row(c).Height(64).Padding(8, 12).Gap(16).Radius(shapeM).AlignItems(ui.Center).Cursor(ui.CursorPointer).
							Transition(colorTransition)
						if playing {
							r.Background(layer(r, s.SecondaryContainer, s.OnSecondaryContainer))
						} else {
							r.Background(layer(r, s.paneColor(), s.OnSurface))
						}
						hovered := r.Hovered()
						ovAlpha := r.AnimateTo("ov", b2f(hovered || playing), motionFade)
						r.Children(func() {
							ui.Box(c).Size(48, 48).Children(func() {
								netimage.Image(c, it.Thumb, netimage.Options{MaxSide: 96}).Size(48, 48).Radius(shapeS)
								if ovAlpha > 0.01 {
									ov := ui.Box(c).Absolute().Fill().Radius(shapeS).Background(s.Scrim.Alpha(0.4 * ovAlpha)).Opacity(ovAlpha).Center()
									ov.Children(func() {
										switch {
										case waiting:
											ui.Spinner(c).Size(20, 20).TextColor(ui.RGB(255, 255, 255))
										case playing && cur.Playing:
											equalizer(c, ov, ui.RGB(255, 255, 255))
										default:
											ui.Icon(c, iconPlay).Size(24, 24).TextColor(ui.RGB(255, 255, 255))
										}
									})
								}
							})
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								col := s.OnSurface
								if playing {
									col = s.OnSecondaryContainer
								}
								text(c, it.Title, bodyLarge, col).SingleLine().Ellipsis("…").FillWidth()
								text(c, it.Subtitle, bodyMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…").FillWidth()
							})
						})
						if it.VideoID != "" {
							r.ContextMenu(func(m *ui.Menu) { a.songMenu(m, it) })
						}
						if r.Clicked() {
							a.openItem(it)
						}
					}
				})
			}
		})
	})
}

// equalizer draws three bars that dance while a track plays.
//
// The bars move on the clock at 60 frames a second rather than with Loop,
// which asks for every frame the display shows: while the playing song is
// in view, Loop rebuilt the whole window at 120Hz on ProMotion. While
// something else animates, they move at that rate too, as the phase comes
// from the clock.
func equalizer(c *ui.Context, at ui.Element, col ui.Color) {
	const period = 1100 * time.Millisecond
	phase := float32(c.Now().UnixNano()%int64(period)) / float32(period)
	c.After(16 * time.Millisecond)
	ui.Row(c).Gap(2).AlignItems(ui.End).Height(14).Children(func() {
		for k := range 3 {
			v := 0.3 + 0.7*math.Abs(math.Sin(float64(phase)*math.Pi*2+float64(k)*1.9))
			ui.Box(c).Width(3).Height(float32(14 * v)).Radius(1.5).Background(col)
		}
	})
}

// artistLink shows an artist's name on one line; with id, the artist's
// page, a click on the name opens it, underlined under the pointer. name is
// the artist's own name for the page's header, if label is just that.
func (a *nativeApp) artistLink(c *ui.Context, label string, ts typeStyle, color ui.Color, id, name string) {
	if id == "" {
		text(c, label, ts, color).SingleLine().Ellipsis("…")
		return
	}
	b := ui.ButtonBase(c).AlignSelf(ui.Start).Shrink(1).MinWidth(0).MaxWidthPercent(100).FocusRing(false).
		Label(label).Tooltip(tr("song.go_artist")).Cursor(ui.CursorPointer)
	hovered := b.Hovered()
	b.Children(func() {
		t := text(c, label, ts, color).SingleLine().Ellipsis("…")
		if hovered {
			t.Underline()
		}
	})
	if b.Clicked() {
		a.openArtist(id, name)
	}
}
