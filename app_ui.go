package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"gophony/internal/config"
	"gophony/internal/i18n"
	"gophony/internal/ytm"
	"image"
	"image/png"
	"math"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	xdraw "golang.org/x/image/draw"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The main window, laid out as an M3 app on a large screen: a navigation
// drawer, a search bar over a content pane, an optional side sheet beside
// it, and the player across the bottom. Colors are roles of the scheme
// (theme.go), sizes M3's 4dp grid, motion M3's easing and durations.

// newRouter makes the pages' router: pages fade through each other over
// M3's medium emphasized duration, and a cover flies from its card into
// the page it opens, as M3's container transform.
func newRouter() *ui.Router {
	r := ui.NewRouter("/home")
	r.Transition = ui.TransitionMatch
	r.Animation = &motionNav
	return r
}

// hero identifies a cover across pages, for the container transform.
type hero struct{ id string }

// windowColor and paneColor are the window's background, behind the
// drawer and the player, and the pane the pages sit in, as Google's M3
// apps on large screens lay them out.
func (s *scheme) windowColor() ui.Color {
	if s.Dark {
		return s.Surface
	}
	return s.ContainerLow
}

func (s *scheme) paneColor() ui.Color {
	if s.Dark {
		return s.ContainerLow
	}
	return s.ContainerLowest
}

// The player bar floats over the bottom of the content pane, one row tall,
// as Apple Music's does: barFloatH is its height, barGap its distance from
// the pane's edges, playerBarHeight the strip it covers at the bottom of
// the window (what Now Playing and the popovers keep clear of), and
// barClear the room a page leaves under its last row so that it can scroll
// out from under the bar.
const (
	barFloatH       = 64
	barGap          = 12
	playerBarHeight = 16 + barGap + barFloatH
	barClear        = barFloatH + 2*barGap + 8
)

// titleBarHeight returns the unified top bar height aligned dead-center with
// the macOS traffic lights (56pt on macOS when TrafficLightPosition.Y == 20).
func titleBarHeight(c *ui.Context) float32 {
	return max(c.TitleBar().Height, 56)
}

func (a *nativeApp) view(c *ui.Context) {
	// The cover first, so that every part of this frame (bar, Now Playing,
	// backdrop) shows the same one.
	a.syncCover(a.p.Snapshot())
	if loc := a.router.Location(); loc != a.shownLoc {
		a.shownLoc = loc
		a.entered(loc)
	}
	root := ui.Box(c).Fill()
	s := m3(c, root)
	root.Background(s.windowColor())

	playbackKeys(c, root, a.playPause, a.p)
	if !a.nowPlaying {
		c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.search.Focus() })
		c.OnShortcut(ui.Cmd, ui.KeyR, a.refreshCurrent)
		c.OnShortcut(ui.Cmd, ui.KeyBackslash, func() { a.sidebarCollapsed = !a.sidebarCollapsed })
		c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.router.Back)
		c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.router.Forward)
	}
	// Escape closes the popover first, over Now Playing too.
	if a.sheet != "" {
		c.OnShortcut(0, ui.KeyEscape, func() { a.sheet = "" })
	}

	if a.sheet != "" {
		a.lastSheet = a.sheet
	}

	// Single synchronized scalar drivers: every coordinated layout change
	// (drawer/topBar/pane, popover, backdrop/nowPlaying/playerBar)
	// moves on the exact same clock and curve so nothing separates.
	sideT := root.AnimateTo("sidebar", b2f(!a.sidebarCollapsed), motionPanel)
	sheetT := root.AnimateTo("sheet", b2f(a.sheet != ""), motionNav)
	npT := root.AnimateTo("np", b2f(a.nowPlaying), motionPanel)

	bar := c.TitleBar()
	barH := titleBarHeight(c)
	// Unified top-bar left rail: traffic lights sit at 20..72pt on macOS,
	// followed by fixed Sidebar Toggle + Back/Forward/Refresh up to X=248,
	// where both the Search Bar and expanded Content Pane start cleanly.
	const sidebarW = float32(248)
	controlsX := float32(20)
	if bar.Left > 0 {
		controlsX = bar.Left + 14
	}

	barScheme := s
	var ns *scheme
	if npT > 0.001 {
		ns = a.nowPlayingView(c, root)
		barScheme = mixScheme(s, ns, npT)
	}

	root.Children(func() {
		// Layer 0: Main workspace above the shared bottom player bar.
		// The sidebar runs the window's full height, with Settings at its
		// foot; the player bar floats over the content pane, not under it.
		ui.Column(c.Key("workspace")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			IgnoreInput(a.nowPlaying).AccessHidden(a.nowPlaying).Children(func() {
			// Full-width unified title/toolbar: stays rock-solid when toggling
			// the sidebar or navigating pages — zero horizontal drift or jump.
			a.topBar(c, s, barH, controlsX, sidebarW)

			// Below the toolbar: rigid sidebar drawer pushing the content pane
			// in exact 1:1 lockstep with sideT. Both siblings stay mounted with
			// stable keys so expanding never remounts the drawer or content tree.
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				a.drawer(c, s, sideT, sidebarW)
				padL := 16 * (1 - sideT)
				paneArea := ui.Box(c.Key("pane")).Grow(1).MinWidth(0).FillHeight().Clip()
				paneArea.Children(func() {
					ui.Box(c.Key("pane-content")).Fill().Padding(0, 16, 16, padL).Children(func() {
						ui.Column(c).Fill().Radius(shapePane).Background(s.paneColor()).Clip().
							Children(func() { a.content(c, s) })
					})
				})
			})
		})

		// Layer 1 & 2: Full-window Now Playing backdrop + upper stage.
		if npT > 0.001 {
			ui.Box(c.Key("np-backdrop")).Absolute().Fill().Opacity(npT).IgnoreInput(true).Children(func() {
				a.backdrop(c, ns)
			})
			ui.Column(c.Key("np-body")).Absolute().Top(0).Left(0).Right(0).Bottom(playerBarHeight).
				Opacity(npT).Translate(0, 20*(1-npT)).
				IgnoreInput(!a.nowPlaying).AccessHidden(!a.nowPlaying).Children(func() {
				a.nowPlayingBody(c, ns)
			})
		}

		// Compact floating popover (Up Next / Equalizer) above the
		// bottom-right dock, over Now Playing as well, in the colors of
		// what it floats over; no dark scrim.
		if sheetT > 0.001 && a.lastSheet != "" {
			a.sideSheet(c, barScheme, sheetT)
		}

		// Layer 3: the one player bar, floating inside the content pane's
		// bottom edge, and widening to the window's when Now Playing opens,
		// on the same clocks as the sidebar and Now Playing.
		paneL := sidebarW*sideT + 16*(1-sideT)
		mix := func(from, to float32) float32 { return from + (to-from)*npT }
		ui.Box(c.Key("player-bar")).Absolute().Left(mix(paneL+barGap, 16)).Right(mix(16+barGap, 16)).
			Bottom(mix(16+barGap, 16)).Height(barFloatH).Children(func() {
			a.playerBar(c, barScheme)
		})
		a.noticeView(c, barScheme, root, mix(16+barGap, 16)+barFloatH+12)
		a.newPlaylistDialog(c, s)
	})
}

// ---- navigation drawer ----------------------------------------------------

func (a *nativeApp) drawer(c *ui.Context, s *scheme, open, width float32) {
	loc := a.router.Location()
	// Rigid drawer slide: inner column keeps a constant width and translates by
	// -width*(1-open) so its right edge stays glued 1:1 to the content pane.
	// Keeping the drawer mounted avoids a Frame-1 mount hitch on expand, while
	// Opacity(0) when fully closed skips painting entirely without allocating
	// an offscreen group-opacity layer during the slide.
	outer := ui.Box(c.Key("drawer")).Width(width * open).Shrink(0).FillHeight().Clip().
		IgnoreInput(a.sidebarCollapsed).AccessHidden(a.sidebarCollapsed)
	if open <= 0.001 {
		outer.Opacity(0)
	}
	outer.Children(func() {
		ui.Column(c).Width(width).FillHeight().Padding(0, 12, 12, 8).
			Translate(-width*(1-open), 0).Children(func() {
			ui.Scroll(c).Grow(1).MinHeight(0).Scrollbars(false).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					nav := func(path string, icon, on *ui.SVG, label string) {
						if navItem(c, s, icon, on, label, loc == path).Clicked() && loc != path {
							// A library page is fetched again as it opens
							// (entered).
							a.router.Push(path)
						}
					}
					nav("/home", iconHome, iconHomeOn, tr("nav.home"))
					nav("/explore", iconExplore, iconExploreOn, tr("nav.explore"))
					ui.Box(c).Height(1).Margin(12, 12).Background(s.OutlineVariant)
					ui.Row(c).Padding(0, 4, 4, 12).AlignItems(ui.Center).Children(func() {
						text(c, tr("nav.library"), titleSmall, s.OnSurfaceVariant).Grow(1)
						if a.loggedIn && dockIconButton(c, s, iconAdd, tr("playlist.new"), false, 28, 18).Clicked() {
							a.openNewPlaylist(ytm.Item{})
						}
					})
					nav("/liked", iconHeart, iconHeartOn, tr("nav.liked"))
					nav("/library", iconLibrary, iconLibraryOn, tr("nav.playlists"))
					nav("/songs", iconMusic, nil, tr("nav.songs"))
					nav("/albums", iconAlbum, iconAlbumOn, tr("nav.albums"))
					nav("/artists", iconArtist, iconArtistOn, tr("nav.artists"))
					nav("/podcasts", iconPodcast, nil, tr("nav.podcasts"))
					nav("/history", iconHistory, nil, tr("nav.history"))
					if a.loggedIn {
						a.loadLibrary()
						for _, it := range a.library {
							nav("/browse/"+url.PathEscape(it.BrowseID), iconPlaylist, nil, a.libraryLabel(it))
						}
					}
				})
			})
			ui.Column(c).Gap(2).PaddingTop(8).Children(func() {
				// Signed in, who and Settings are one row: the account, with
				// the gear at its end; signed out, the card asking to sign
				// in, and Settings under it.
				if !a.loggedIn {
					signInCard(c, s)
				}
				a.accountChip(c, s, loc == "/settings")
			})
		})
	})
}

// ---- top bar --------------------------------------------------------------

func (a *nativeApp) topBar(c *ui.Context, s *scheme, barH, controlsX, sidebarW float32) {
	loc := a.router.Location()
	sideLabel := tr("top.hide_sidebar")
	if a.sidebarCollapsed {
		sideLabel = tr("top.show_sidebar")
	}
	// Fixed full-width unified toolbar: left section spans exactly sidebarW so
	// the Search Bar starts right above the expanded content pane's left edge
	// and never jumps when toggling the sidebar or switching pages.
	ui.Row(c).Height(barH).PaddingRight(16).AlignItems(ui.Center).DragWindow().Children(func() {
		ui.Row(c).Width(sidebarW).PaddingLeft(controlsX).Gap(2).AlignItems(ui.Center).Children(func() {
			if dockIconButton(c, s, iconSidebar, sideLabel, !a.sidebarCollapsed, 34, 19).Clicked() {
				a.sidebarCollapsed = !a.sidebarCollapsed
			}
			ui.Box(c).Width(8)
			if dockIconButton(c, s, iconBack, tr("top.back"), false, 34, 19).Disabled(!a.router.CanGoBack()).Clicked() {
				a.router.Back()
			}
			if dockIconButton(c, s, iconForward, tr("top.forward"), false, 34, 19).Disabled(!a.router.CanGoForward()).Clicked() {
				a.router.Forward()
			}
			if dockIconButton(c, s, iconRestore, tr("top.refresh"), false, 34, 18).Disabled(loc == "/settings").Clicked() {
				a.refreshCurrent()
			}
		})
		a.searchBar(c, s)
		ui.Spacer(c)
		// With the drawer, and its sign-in card, hidden, the bar offers it.
		if !a.loggedIn && a.sidebarCollapsed {
			if filledButton(c, s, iconUser, tr("nav.signin")).Clicked() {
				signIn()
			}
		}
	})
}

// signInCard invites a signed-out user to sign in, at the foot of the
// drawer above Settings: an M3 filled card with a full-width button.
// homeTitle greets the account signed in by its first name, as "Hi, Ada",
// or is just Home.
func (a *nativeApp) homeTitle() string {
	if !a.loggedIn || a.account.Name == "" {
		return tr("nav.home")
	}
	name := a.account.Name
	if f := strings.Fields(name); len(f) > 1 && !hasCJK(name) {
		name = f[0] // "Ada Lovelace" → "Ada"; 张三 stays whole
	}
	return fmt.Sprintf(tr("home.greeting"), name)
}

// hasCJK reports whether s has Chinese, Japanese or Korean in it, whose
// names are not cut at a space.
func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}
	return false
}

// appLogo is the app's icon, small, for the drawer when no one is signed
// in: decoded and scaled once.
var appLogo = sync.OnceValue(func() *ui.Bitmap {
	src, err := png.Decode(bytes.NewReader(appIconPNG))
	if err != nil {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, 96, 96))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	return ui.NewBitmap(dst)
})

// avatar is the signed-in account's photo in a circle, or, while it has
// none, the first letter of its name, or a person.
func avatar(c *ui.Context, s *scheme, acc ytm.Account, size float32) {
	ui.Box(c).Size(size, size).Shrink(0).Radius(shapeFull).Background(s.PrimaryContainer).Clip().Center().Children(func() {
		switch {
		case acc.Photo != "":
			netimage.Image(c.Key(acc.Photo), acc.Photo, netimage.Options{MaxSide: int(3 * size)}).Size(size, size).Fit(ui.Cover)
		case acc.Name != "":
			r := []rune(strings.ToUpper(acc.Name))[:1]
			text(c, string(r), titleMedium, s.OnPrimaryContainer).FontSize(size * 0.45).FontWeight(600)
		default:
			ui.Icon(c, iconUser).Size(size*0.55, size*0.55).TextColor(s.OnPrimaryContainer)
		}
	})
}

// accountChip, at the foot of the drawer, is the account signed in and
// the way to Settings in one: its photo and name, and a gear at the end;
// a click anywhere on it opens Settings, and it shows selected there.
func (a *nativeApp) accountChip(c *ui.Context, s *scheme, on bool) {
	b := ui.ButtonBase(c).FillWidth().Height(52).Padding(0, 14, 0, 10).Gap(12).Radius(shapeFull).AlignItems(ui.Center).
		FocusRing(false).Label(tr("nav.settings")).Tooltip(tr("nav.settings")).Selected(on).Transition(colorTransition)
	fg := s.OnSurfaceVariant
	if on {
		b.Background(layer(b, s.SecondaryContainer, s.OnSecondaryContainer))
		fg = s.OnSecondaryContainer
	} else {
		b.Background(layer(b, s.SecondaryContainer.Alpha(0), s.OnSurface))
	}
	if b.Clicked() && !on {
		a.router.Push("/settings")
	}
	b.Children(func() {
		name, sub := a.account.Name, a.account.Handle
		switch {
		case !a.loggedIn:
			// No one signed in: the app itself, in the account's place.
			name, sub = appName, tr("settings.not_signed_in")
			if logo := appLogo(); logo != nil {
				ui.Image(c, logo).Size(30, 30).Radius(7).Shrink(0)
			} else {
				avatar(c, s, ytm.Account{}, 30)
			}
		default:
			if name == "" {
				name = tr("settings.signed_in")
			}
			avatar(c, s, a.account, 30)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			text(c, name, labelLarge, s.OnSurface).FontWeight(600).SingleLine().Ellipsis("…")
			if sub != "" {
				text(c, sub, bodySmall, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
			}
		})
		ui.Icon(c, iconSettings).Size(22, 22).TextColor(fg)
	})
}

func signInCard(c *ui.Context, s *scheme) {
	ui.Column(c).Margin(0, 0, 8, 0).Padding(14, 16, 16, 16).Gap(10).Radius(shapeL).
		Background(s.SecondaryContainer).Children(func() {
		// Who is (not) signed in shows in the row under the card.
		text(c, tr("nav.signin_prompt"), bodySmall, s.OnSecondaryContainer.Alpha(0.9)).Wrap()
		if filledButton(c, s, nil, tr("nav.signin")).FillWidth().Justify(ui.Center).Clicked() {
			signIn()
		}
	})
}

// searchBar is an M3 search bar: a full-round field centered vertically on the
// titlebar axis, with a leading search icon and crisp active ring on focus.
func (a *nativeApp) searchBar(c *ui.Context, s *scheme) {
	bar := ui.Row(c).Height(38).Width(520).Shrink(1).MinWidth(220).PaddingX(14).Gap(10).
		Radius(shapeFull).AlignItems(ui.Center).Cursor(ui.CursorText).
		Transition(ui.ElementTransition{Duration: durFast, Ease: easeStandard, Colors: true, Shadows: true})
	focused := bar.FocusWithin()
	bg := s.ContainerHigh
	if focused {
		bg = s.ContainerHighest
		bar.Border(1.5, s.Primary.Alpha(0.75))
		elevation(bar, 1)
	} else {
		bar.Border(1, s.OutlineVariant.Alpha(0.35))
	}
	bar.Background(layer(bar, bg, s.OnSurface))
	bar.Children(func() {
		ui.Icon(c, iconSearch).Size(19, 19).TextColor(s.OnSurfaceVariant)
		f := ui.TextInputBase(c, &a.query).Grow(1).MinWidth(0).Placeholder(tr("top.search_placeholder")).
			PlaceholderColor(s.OnSurfaceVariant).TextColor(s.OnSurface).FontSize(bodyMedium.size).
			Label(tr("top.search_label")).Bind(&a.search)
		if f.Submitted() {
			a.submitSearch(a.query)
		}
		if a.query != "" {
			if dockIconButton(c, s, iconClose, tr("top.clear"), false, 26, 16).Clicked() {
				a.query = ""
				a.search.Focus()
			}
		}
	})
	if bar.Clicked() {
		a.search.Focus()
	}
}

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
					text(c, artist, bodySmall, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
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

// ---- floating utility popover (Up Next / Equalizer) -----------------------

// sideSheet renders Up Next / Equalizer as a compact floating popover anchored
// right above the bottom-right player dock, with no darkening scrim over the
// main workspace.
func (a *nativeApp) sideSheet(c *ui.Context, s *scheme, t float32) {
	closing := a.sheet == ""
	// Transparent click-outside catcher above the player bar (zero dimming).
	dismiss := ui.Box(c.Key("sheet-dismiss")).Absolute().Top(0).Left(0).Right(0).Bottom(playerBarHeight).
		IgnoreInput(closing)
	if dismiss.Clicked() {
		a.sheet = ""
	}

	which := a.sheet
	if which == "" {
		which = a.lastSheet
	}
	bg := s.paneColor()
	border := s.OutlineVariant.Alpha(0.55)
	if s.Dark {
		bg = s.Container
		border = s.OutlineVariant.Alpha(0.75)
	}
	sc := 0.94 + 0.06*t
	sheet := ui.Column(c.Key("sheet")).Absolute().Right(16+barGap).Bottom(playerBarHeight+8).
		Width(360).Height(480).MaxHeightPercent(74).
		Radius(shapePane).Background(bg).Border(1, border).Clip().
		TransformOrigin(0.85, 1.0).Scale(sc, sc).Translate(0, 14*(1-t)).Opacity(t).
		IgnoreInput(closing).AccessHidden(closing)
	if s.Dark {
		sheet.Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.48)).Shadow(0, 2, 10, 0, ui.RGBA(0, 0, 0, 0.28))
	} else {
		sheet.Shadow(0, 10, 28, 0, ui.RGBA(0, 0, 0, 0.12)).Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.06))
	}
	sheet.Children(func() {
		title := map[string]string{"queue": tr("player.up_next"), "eq": tr("player.equalizer")}[which]
		ui.Row(c).Height(52).Padding(0, 12, 0, 18).AlignItems(ui.Center).Children(func() {
			text(c, title, titleMedium, s.OnSurface).FontWeight(600).Grow(1)
			if which == "queue" && a.queueBusy {
				ui.Spinner(c).Size(16, 16).TextColor(s.Primary).MarginRight(6)
			}
			if dockIconButton(c, s, iconClose, tr("player.close"), false, 32, 18).Clicked() {
				a.sheet = ""
			}
		})
		ui.Box(c).Height(1).Background(s.OutlineVariant.Alpha(0.45))
		switch which {
		case "queue":
			a.queueList(c, s)
		case "eq":
			ui.Scroll(c).Grow(1).MinHeight(0).Margin(6, 3, 10, 0).Children(func() { equalizerPanel(c, s) })
		}
	})
}

func (a *nativeApp) queueList(c *ui.Context, s *scheme) {
	if len(a.queue) == 0 {
		text(c, tr("queue.empty"), bodyMedium, s.OnSurfaceVariant).Padding(16, 20)
		return
	}
	ui.List(c.Key("queue"), nil, len(a.queue), func(i int) {
		q := a.queue[i]
		if a.pending(q.VideoID, a.p.Snapshot()) {
			q.Selected = true
		}
		r := ui.Row(c).Margin(0, 10).Padding(6, 10).Gap(12).Height(58).Radius(shapeM).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Transition(colorTransition)
		if q.Selected {
			r.Background(layer(r, s.SecondaryContainer, s.OnSecondaryContainer))
		} else {
			r.Background(layer(r, s.OnSurface.Alpha(0), s.OnSurface))
		}
		r.Children(func() {
			netimage.Image(c, q.Thumb, netimage.Options{MaxSide: 88}).Size(44, 44).Radius(shapeS)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				col := s.OnSurface
				if q.Selected {
					col = s.OnSecondaryContainer
				}
				text(c, q.Title, bodyMedium, col).FontWeight(500).SingleLine().Ellipsis("…")
				text(c, q.Artist, bodySmall, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
			})
			text(c, q.Duration, labelSmall, s.OnSurfaceVariant).FontFeatures("tnum")
		})
		if r.Clicked() && q.Endpoint != "" {
			a.startPlaying(q.VideoID)
			a.play(q.Endpoint)
			go func() {
				time.Sleep(800 * time.Millisecond)
				a.win.Update(a.refreshQueue)
			}()
		}
	}).Grow(1).Margin(6, 3, 10, 0).PaddingBottom(6)
}

// ---- pages ----------------------------------------------------------------

func (a *nativeApp) content(c *ui.Context, s *scheme) {
	a.router.View(c, func(r *ui.Route) {
		switch {
		case r.Match("/home"):
			r.Title(tr("nav.home"))
			a.pageView(c, s, "home", a.homeTitle(), func(ctx context.Context) (*ytm.Page, error) { return a.api.Browse(ctx, "FEmusic_home", "") })
		case r.Match("/explore"):
			r.Title(tr("nav.explore"))
			a.pageView(c, s, "explore", tr("nav.explore"), func(ctx context.Context) (*ytm.Page, error) { return a.api.Browse(ctx, "FEmusic_explore", "") })
		case r.Match("/liked"):
			r.Title(tr("nav.liked"))
			if a.needsSignIn(c, s, tr("nav.liked")) {
				return
			}
			a.pageView(c, s, "liked", "", func(ctx context.Context) (*ytm.Page, error) { return a.api.Browse(ctx, "VLLM", "") })
		case r.Match("/library"):
			r.Title(tr("nav.playlists"))
			if a.needsSignIn(c, s, tr("nav.playlists")) {
				return
			}
			a.pageView(c, s, "library", tr("nav.playlists"), func(ctx context.Context) (*ytm.Page, error) {
				return a.api.Browse(ctx, "FEmusic_liked_playlists", "")
			})
		case r.Match("/songs"):
			r.Title(tr("nav.songs"))
			if a.needsSignIn(c, s, tr("nav.songs")) {
				return
			}
			a.pageView(c, s, "songs", tr("nav.songs"), func(ctx context.Context) (*ytm.Page, error) {
				return a.api.Browse(ctx, "FEmusic_liked_videos", "")
			})
		case r.Match("/podcasts"):
			r.Title(tr("nav.podcasts"))
			if a.needsSignIn(c, s, tr("nav.podcasts")) {
				return
			}
			a.pageView(c, s, "podcasts", tr("nav.podcasts"), func(ctx context.Context) (*ytm.Page, error) {
				return a.api.Browse(ctx, "FEmusic_library_non_music_audio_list", "")
			})
		case r.Match("/history"):
			r.Title(tr("nav.history"))
			if a.needsSignIn(c, s, tr("nav.history")) {
				return
			}
			a.pageView(c, s, "history", tr("nav.history"), func(ctx context.Context) (*ytm.Page, error) {
				return a.api.Browse(ctx, "FEmusic_history", "")
			})
		case r.Match("/artists"):
			r.Title(tr("nav.artists"))
			if a.needsSignIn(c, s, tr("nav.artists")) {
				return
			}
			a.pageView(c, s, "artists", tr("nav.artists"), func(ctx context.Context) (*ytm.Page, error) {
				return a.api.Browse(ctx, "FEmusic_library_corpus_artists", "")
			})
		case r.Match("/albums"):
			r.Title(tr("nav.albums"))
			if a.needsSignIn(c, s, tr("nav.albums")) {
				return
			}
			a.pageView(c, s, "albums", tr("nav.albums"), func(ctx context.Context) (*ytm.Page, error) {
				return a.api.Browse(ctx, "FEmusic_liked_albums", "")
			})
		case r.Match("/settings"):
			r.Title(tr("nav.settings"))
			a.settingsPage(c, s)
		case r.Match("/search"):
			q := r.Query("q")
			r.Title(q)
			a.pageView(c, s, "search:"+q, tr("page.results_prefix")+q+tr("page.results_suffix"), func(ctx context.Context) (*ytm.Page, error) { return a.api.Search(ctx, q) })
		case r.Match("/browse/{id}"):
			id, params := r.Param("id"), r.Query("params")
			a.pageView(c, s, "browse:"+id+":"+params, "", func(ctx context.Context) (*ytm.Page, error) { return a.api.Browse(ctx, id, params) })
		default:
			text(c, tr("page.not_found"), headlineSmall, s.OnSurface).Padding(32)
		}
	}).Grow(1)
}

func (a *nativeApp) needsSignIn(c *ui.Context, s *scheme, what string) bool {
	if a.loggedIn {
		return false
	}
	ui.Column(c).Grow(1).Center().Gap(16).Padding(40).Children(func() {
		ui.Box(c).Size(96, 96).Radius(shapeXL).Background(s.SecondaryContainer).Center().Children(func() {
			ui.Icon(c, iconUser).Size(48, 48).TextColor(s.OnSecondaryContainer)
		})
		text(c, what, headlineSmall, s.OnSurface)
		text(c, tr("page.signin_body"), bodyLarge, s.OnSurfaceVariant)
		if filledButton(c, s, nil, tr("nav.signin")).Clicked() {
			signIn()
		}
	})
	return true
}

// row is one row of a page's list: the page is a single virtualized list,
// so that pages of any length scroll smoothly.
type row struct {
	kind    int
	section int
	item    int
}

const (
	rowTitle = iota
	rowHeader
	rowSection
	rowCards
	rowTrack
	rowTop
	rowStatus
	rowSongGrid
)

// pagePad is the margin of a page's content inside the pane.
const pagePad = 32

func (a *nativeApp) pageView(c *ui.Context, s *scheme, key, title string, fetch func(context.Context) (*ytm.Page, error)) {
	pl := a.load(key, fetch)
	id := strings.TrimPrefix(key, "browse:")
	id = id[:strings.IndexByte(id+":", ':')]
	if pl.loading {
		if strings.HasPrefix(key, "browse:") && a.previews[id] != nil {
			// Render the clicked item's header right away so the router's
			// Hero container transform flies the cover seamlessly into place.
			ui.Column(c).Grow(1).Children(func() {
				a.header(c, s, a.previews[id], &ytm.Page{}, id)
				ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c).Size(36, 36).TextColor(s.Primary) })
			})
			return
		}
		ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c).Size(40, 40).TextColor(s.Primary) })
		return
	}
	if pl.err != nil {
		ui.Column(c).Grow(1).Center().Gap(16).Padding(40).Children(func() {
			text(c, tr("page.load_error"), headlineSmall, s.OnSurface)
			text(c, pl.err.Error(), bodyMedium, s.OnSurfaceVariant).Wrap().MaxWidth(420).TextAlign(ui.Center)
			if tonalButton(c, s, iconRestore, tr("page.try_again")).Clicked() {
				delete(a.pages, key)
			}
		})
		return
	}
	page := pl.page
	rows := pl.pageRows(title != "")
	ls := a.lists[key]
	if ls == nil {
		ls = &ui.ListState{}
		a.lists[key] = ls
	}
	// A row is its item, not its index: hover and play animations, and the
	// place scrolled to, stay with the song when rows load or the page is
	// fetched again.
	ls.Key = func(i int) any {
		if i < len(rows) {
			return rows[i]
		}
		return i
	}
	// An album's browse id is MPRE…, in any language; its subtitle, which
	// this looked at, says "Album" only in English.
	album := page.Header != nil && !page.Header.Banner && strings.HasPrefix(id, "MPRE")
	// The songs' menus can take a song out of a playlist of the user's.
	a.lib.listKey, a.lib.listPlaylist, a.lib.listEditable = key, "", false
	if h := page.Header; h != nil {
		a.lib.listPlaylist, a.lib.listEditable = h.PlaylistID, h.Editable
	}
	ui.List(c.Key(key), ls, len(rows), func(i int) {
		r := rows[i]
		if i >= len(rows)-4 {
			a.loadMore(pl)
		}
		switch r.kind {
		case rowTitle:
			text(c, title, headlineLarge, s.OnSurface).Padding(22, pagePad, 0, pagePad)
		case rowHeader:
			a.header(c, s, page.Header, page, id)
		case rowSection:
			a.sectionHeader(c, s, page.Sections[r.section])
		case rowCards:
			a.cards(c, s, page.Sections[r.section])
		case rowSongGrid:
			a.songGrid(c, s, page.Sections[r.section])
		case rowTop:
			a.topResult(c, s, page.Sections[r.section].Items[0])
		case rowTrack:
			a.track(c, s, page.Sections[r.section].Items[r.item], r.item, album)
		case rowStatus:
			ui.Row(c).Padding(32).Justify(ui.Center).Children(func() {
				switch {
				case pl.more:
					ui.Spinner(c).Size(28, 28).TextColor(s.Primary)
				case !pl.moreFail.IsZero() && page.Continuation != "":
					if tonalButton(c, s, iconRestore, tr("page.try_again")).Clicked() {
						pl.moreFail = time.Time{}
						a.loadMore(pl)
					}
				default:
					text(c, tr("page.nothing_yet"), bodyLarge, s.OnSurfaceVariant)
				}
			})
		}
	}).Grow(1).Margin(10, 3, 10, 0).PaddingBottom(barClear)
}

// pageRows returns the rows of the page, building them again only when its
// sections changed: a load, a continuation, a refetch.
func (pl *pageLoad) pageRows(titled bool) []row {
	page := pl.page
	items := 0
	for _, sec := range page.Sections {
		items += len(sec.Items)
	}
	failed := 0
	if !pl.moreFail.IsZero() && page.Continuation != "" {
		failed = 1
	}
	sig := [4]int{len(page.Sections), items, b2i(pl.more)<<2 | b2i(titled)<<1 | b2i(page.Header != nil), failed}
	if pl.rows != nil && sig == pl.rowsSig {
		return pl.rows
	}
	rows := make([]row, 0, items+2*len(page.Sections)+2)
	if page.Header != nil {
		rows = append(rows, row{kind: rowHeader})
	} else if titled {
		rows = append(rows, row{kind: rowTitle})
	}
	for si, sec := range page.Sections {
		switch sec.Kind {
		case ytm.SectionList:
			if sec.Title != "" {
				rows = append(rows, row{kind: rowSection, section: si})
			}
			if sec.Carousel && page.Header == nil {
				rows = append(rows, row{kind: rowSongGrid, section: si})
				continue
			}
			for ii := range sec.Items {
				rows = append(rows, row{kind: rowTrack, section: si, item: ii})
			}
		case ytm.SectionTop:
			rows = append(rows, row{kind: rowSection, section: si}, row{kind: rowTop, section: si})
			for ii := range sec.Items[1:] {
				rows = append(rows, row{kind: rowTrack, section: si, item: ii + 1})
			}
		default:
			if sec.Title != "" {
				rows = append(rows, row{kind: rowSection, section: si})
			}
			rows = append(rows, row{kind: rowCards, section: si})
		}
	}
	if len(page.Sections) == 0 || pl.more || failed == 1 {
		rows = append(rows, row{kind: rowStatus})
	}
	pl.rows, pl.rowsSig = rows, sig
	return rows
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (a *nativeApp) sectionHeader(c *ui.Context, s *scheme, sec ytm.Section) {
	ui.Row(c).Padding(20, pagePad-12, 10, pagePad).AlignItems(ui.End).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			if sec.Kicker != "" {
				text(c, sec.Kicker, labelLarge, s.OnSurfaceVariant)
			}
			title := sec.Title
			if sec.Kind == ytm.SectionTop {
				title = tr("page.top_result")
			}
			text(c, title, titleLarge, s.OnSurface).FontWeight(500).SingleLine().Ellipsis("…")
		})
		if sec.MoreID != "" {
			if textButton(c, s, tr("page.see_all")).Clicked() {
				a.router.Push("/browse/" + url.PathEscape(sec.MoreID))
			}
		}
	})
}

func (a *nativeApp) header(c *ui.Context, s *scheme, h *ytm.Header, page *ytm.Page, id string) {
	if h.Banner {
		// An artist: a wide picture under a scrim, the name over it.
		ui.Box(c).Margin(6, 16, 0, 16).Height(320).Radius(shapeL).Clip().Children(func() {
			if h.Thumb != "" {
				netimage.Image(c, h.Thumb, netimage.Options{MaxSide: 1280}).Absolute().Fill().Fit(ui.Cover).ObjectPosition(0.5, 0.25)
			}
			ui.Box(c).Absolute().Fill().Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.66), 180)
			ui.Column(c).Absolute().Left(28).Right(28).Bottom(28).Gap(16).Children(func() {
				text(c, h.Title, typeStyle{57, 400, 64, -0.25}, ui.RGB(255, 255, 255)).SingleLine().Ellipsis("…")
				ui.Row(c).Gap(8).Children(func() {
					if h.Shuffle != "" && filledButton(c, s, iconShuffle, tr("page.shuffle")).Clicked() {
						a.play(h.Shuffle)
					}
					if h.Play != "" && tonalButton(c, s, iconRadio, tr("page.radio")).Clicked() {
						a.play(h.Play)
					}
					if a.loggedIn && h.ChannelID != "" {
						icon, label := iconAdd, tr("page.follow")
						if h.Followed {
							icon, label = iconCheck, tr("page.following")
						}
						if tonalButton(c, s, icon, label).Clicked() {
							a.toggleFollowed(h)
						}
					}
				})
			})
		})
		return
	}
	first := firstPlayable(page)
	ui.Row(c).Padding(32, pagePad, 16, pagePad).Gap(32).AlignItems(ui.End).Children(func() {
		if h.Thumb != "" {
			img := netimage.Image(c, h.Thumb, netimage.Options{MaxSide: 544, NoFade: true}).Size(240, 240).Radius(shapeL).
				Transition(ui.ElementTransition{Duration: durNav, Ease: easeStandard, Match: hero{id}, Fly: true, ScaleContent: true})
			elevation(img, 2)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
			if h.Subtitle != "" {
				text(c, h.Subtitle, labelLarge, s.Primary).SingleLine().Ellipsis("…")
			}
			text(c, h.Title, displaySmall, s.OnSurface).FontWeight(500).MaxLines(2).Ellipsis("…")
			if h.Strapline != "" {
				text(c, h.Strapline, titleMedium, s.OnSurface).SingleLine().Ellipsis("…")
			}
			if h.Second != "" {
				text(c, h.Second, bodyMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
			}
			if h.Description != "" {
				text(c, h.Description, bodyMedium, s.OnSurfaceVariant).MaxLines(3).Ellipsis("…").MaxWidth(640)
			}
			ui.Row(c).Gap(8).MarginTop(12).Children(func() {
				play := h.Play
				if play == "" {
					play = first
				}
				if filledButton(c, s, iconPlay, tr("player.play")).Disabled(play == "").Clicked() {
					a.play(play)
				}
				if sh := a.shuffleFor(page, play); sh != "" {
					if tonalButton(c, s, iconShuffle, tr("page.shuffle")).Clicked() {
						a.play(sh)
					}
				}
				if a.loggedIn && h.CanSave && h.PlaylistID != "" {
					icon, label := iconBookmark, tr("page.save")
					if h.Saved {
						icon, label = iconBookmarkOn, tr("page.saved_state")
					}
					if tonalButton(c, s, icon, label).Clicked() {
						a.toggleSaved(h)
					}
				}
			})
		})
	})
}

// shuffleFor is shuffleOf, kept with the page: it decodes JSON, and the
// header asks on every frame it shows.
func (a *nativeApp) shuffleFor(page *ytm.Page, play string) string {
	var pl *pageLoad
	for _, l := range a.pages {
		if l.page == page {
			pl = l
			break
		}
	}
	if pl == nil {
		return shuffleOf(play)
	}
	if pl.shuffle == nil {
		pl.shuffle = map[string]string{}
	}
	sh, ok := pl.shuffle[play]
	if !ok {
		sh = shuffleOf(play)
		pl.shuffle[play] = sh
	}
	return sh
}

func firstPlayable(p *ytm.Page) string {
	for _, s := range p.Sections {
		if s.Kind == ytm.SectionList {
			for _, it := range s.Items {
				if it.Play != "" {
					return it.Play
				}
			}
		}
	}
	return ""
}

// shuffleOf turns a playlist's play endpoint into its shuffle, as YouTube
// Music's Shuffle button does (params "wAEB8gECKAE%3D").
func shuffleOf(play string) string {
	var e map[string]map[string]any
	if json.Unmarshal([]byte(play), &e) != nil {
		return ""
	}
	id := ""
	for _, v := range e {
		if s, ok := v["playlistId"].(string); ok {
			id = s
		}
	}
	if id == "" {
		return ""
	}
	b, _ := json.Marshal(map[string]any{"watchPlaylistEndpoint": map[string]any{"playlistId": id, "params": "wAEB8gECKAE%3D"}})
	return string(b)
}

func (a *nativeApp) cards(c *ui.Context, s *scheme, sec ytm.Section) {
	if sec.Kind == ytm.SectionGrid {
		ui.Row(c).Wrap().Gap(8).PaddingX(pagePad - 12).Children(func() {
			for _, it := range sec.Items {
				a.card(c, s, it, 168)
			}
		})
		return
	}
	fadedShelf(c, s, shelfKey("cards", sec), func() {
		ui.Row(c).Gap(4).Padding(0, pagePad+16, 0, pagePad-12).Children(func() {
			for _, it := range sec.Items {
				a.card(c, s, it, 168)
			}
		})
	})
}

// fadedShelf is a shelf that scrolls sideways, its right edge fading into
// the pane. The fade is a gradient drawn over the edge, not a mask: a
// mask renders the whole shelf offscreen on every frame, for each shelf
// in view, and made scrolling a page of shelves stutter.
//
// The shelf scrolls itself rather than being a scroll container: a
// touchpad's swipe down the page is never quite straight, and a container
// that scrolls sideways takes every event with any sideways part, so the
// page stopped and the shelf slid instead. Here each swipe picks its axis
// as it starts, as browsers do: mostly sideways, the shelf takes it;
// mostly down, it goes on to the page.
func fadedShelf(c *ui.Context, s *scheme, key string, body func()) {
	sh := shelfScrollOf(key)
	view := ui.Row(c.Key(key)).FillWidth().Clip()
	view.HandleInput(func(ev ui.InputEvent) bool { return sh.scroll(ev) })
	view.Children(func() {
		content := ui.Box(c).Shrink(0).Translate(-sh.x, 0).Children(body)
		sh.max = max(0, content.LayoutBounds().W-view.LayoutBounds().W)
		sh.x = min(sh.x, sh.max)
		pane := s.paneColor()
		ui.Box(c).Absolute().Top(0).Bottom(0).Right(0).Width(56).IgnoreInput(true).Gradient(pane.Alpha(0), pane, 90)
	})
}

// shelfScroll is where a shelf is scrolled to, and the axis of the swipe
// going on over it.
type shelfScroll struct {
	x, max float32
	axis   int8 // 0 not yet known, 1 sideways, 2 down the page
	last   time.Time
}

// shelfGesture is the pause after which a scroll is a new swipe, whose
// axis is chosen again; momentum keeps the events of a fling closer.
const shelfGesture = 180 * time.Millisecond

var shelfScrolls = map[string]*shelfScroll{}

func shelfScrollOf(key string) *shelfScroll {
	sh := shelfScrolls[key]
	if sh == nil {
		sh = &shelfScroll{}
		shelfScrolls[key] = sh
	}
	return sh
}

// scroll takes a scroll over the shelf, and reports whether it did.
func (sh *shelfScroll) scroll(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll {
		return false
	}
	dx, dy := ev.DX, ev.DY
	if ev.Mods&ui.Shift != 0 && dx == 0 {
		dx, dy = dy, 0 // Shift turns a wheel sideways
	}
	if ev.Time.Sub(sh.last) > shelfGesture {
		sh.axis = 0
	}
	sh.last = ev.Time
	if sh.axis == 0 {
		switch ax, ay := abs32(dx), abs32(dy); {
		case ax > ay:
			sh.axis = 1
		case ay > 0:
			sh.axis = 2
		}
	}
	if sh.axis != 1 {
		return false
	}
	x := max(0, min(sh.x+dx, sh.max))
	if x == sh.x {
		return false // at its end: the swipe goes on, as to go back a page
	}
	sh.x = x
	return true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// shelfKey tells shelves apart, for their scroll state: by title and first
// item, since shelves may share a title or have none.
func shelfKey(kind string, sec ytm.Section) string {
	k := kind + "\x00" + sec.Title
	if len(sec.Items) > 0 {
		it := sec.Items[0]
		k += "\x00" + it.BrowseID + it.VideoID + it.Title
	}
	return k
}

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

// ---- settings -------------------------------------------------------------

func (a *nativeApp) settingsPage(c *ui.Context, s *scheme) {
	st := settings.Get()
	change := func(fn func(*config.Settings)) {
		applySettings(settings.Change(fn))
	}
	ui.Scroll(c.Key("settings")).Grow(1).Margin(10, 3, 10, 0).Children(func() {
		ui.Column(c).MaxWidth(840).Padding(16, pagePad, barClear, pagePad).Gap(6).Children(func() {
			text(c, tr("settings.title"), headlineLarge, s.OnSurface).MarginBottom(4)

			settingsSection(c, s, tr("settings.account"), func() {
				settingsCard(c, s, func() {
					if a.loggedIn {
						// Who is signed in: the photo, name and handle of the
						// Google account, as YouTube Music's own menu shows.
						ui.Row(c).MinHeight(76).Padding(12, 24).Gap(16).AlignItems(ui.Center).Children(func() {
							avatar(c, s, a.account, 48)
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								name, sub := a.account.Name, a.account.Handle
								if name == "" {
									name = tr("settings.signed_in")
								}
								text(c, name, titleMedium, s.OnSurface).SingleLine().Ellipsis("…")
								if sub != "" {
									text(c, sub, bodyMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
								}
							})
							if outlinedButton(c, s, iconLogout, tr("settings.sign_out")).Clicked() {
								signOut()
							}
						})
						// Off by default on YouTube Music: then what was liked in
						// YouTube's other apps is missing from Liked Songs.
						a.loadAccountSettings()
						if a.acct.Quality != 0 {
							ui.Box(c).Height(1).Background(s.OutlineVariant)
							settingSwitch(c, s, tr("settings.youtube_likes"), a.acct.YouTubeLikes, a.setYouTubeLikes)
						}
					} else {
						settingRow(c, s, tr("settings.not_signed_in"), func() {
							if filledButton(c, s, nil, tr("nav.signin")).Clicked() {
								signIn()
							}
						})
					}
				})
			})

			settingsSection(c, s, tr("settings.appearance"), func() {
				settingsCard(c, s, func() {
					ui.Row(c).MinHeight(60).Padding(10, 24).Gap(16).AlignItems(ui.Center).Children(func() {
						text(c, tr("settings.theme"), titleMedium, s.OnSurface).Grow(1)
						appearance := st.Appearance
						if appearance == "" {
							appearance = "system"
						}
						if v, ok := dropdown(c.Key("appearance"), s, appearance, []option{
							{"system", tr("settings.system")}, {"light", tr("settings.light")}, {"dark", tr("settings.dark")},
						}, tr("settings.theme")); ok {
							change(func(x *config.Settings) { x.Appearance = v })
						}
					})
					ui.Box(c).Height(1).Background(s.OutlineVariant)
					ui.Row(c).MinHeight(60).Padding(10, 24).Gap(16).AlignItems(ui.Center).Children(func() {
						text(c, tr("settings.language"), titleMedium, s.OnSurface).Grow(1)
						curLang := st.Language
						if curLang == "" {
							curLang = "auto"
						}
						opts := make([]option, 0, len(i18n.Languages))
						for _, l := range i18n.Languages {
							label := l.Name
							if l.ID == "auto" {
								label = tr("settings.lang_auto")
							}
							opts = append(opts, option{l.ID, label})
						}
						if v, ok := dropdown(c.Key("language"), s, curLang, opts, tr("settings.language")); ok {
							change(func(x *config.Settings) { x.Language = v })
						}
					})
				})
			})

			settingsSection(c, s, tr("settings.playback"), func() {
				settingsCard(c, s, func() {
					settingSwitch(c, s, tr("settings.close_to_tray"), st.CloseToTray, func(v bool) {
						change(func(x *config.Settings) { x.CloseToTray = v })
					})
					settingSwitch(c, s, tr("settings.notifications"), st.Notifications, func(v bool) {
						change(func(x *config.Settings) { x.Notifications = v })
					})
					settingSwitch(c, s, tr("settings.shortcuts"), st.GlobalShortcuts, func(v bool) {
						change(func(x *config.Settings) { x.GlobalShortcuts = v })
					})
					settingSwitch(c, s, tr("settings.tray_title"), st.TrayTitle, func(v bool) {
						change(func(x *config.Settings) { x.TrayTitle = v })
					})
					settingSwitch(c, s, tr("settings.mini_top"), st.MiniPlayerOnTop, func(v bool) {
						change(func(x *config.Settings) { x.MiniPlayerOnTop = v })
					})
					settingSwitch(c, s, tr("settings.discord"), st.Discord, func(v bool) {
						change(func(x *config.Settings) { x.Discord = v })
					})
				})
			})

			settingsSection(c, s, "Last.fm", func() {
				settingsCard(c, s, func() { a.lastfmSettings(c, s, st, change) })
			})

			settingsSection(c, s, tr("settings.sound"), func() {
				settingsCard(c, s, func() {
					settingRow(c, s, tr("player.equalizer"), func() {
						if tonalButton(c, s, iconTune, tr("settings.open")).Clicked() {
							a.sheet = "eq"
						}
					})
				})
			})

			// The stream is YouTube Music's own, at the quality it picks for
			// the account and connection; the app does not choose another.
			settingsSection(c, s, tr("settings.quality"), func() {
				settingsCard(c, s, func() {
					settingRow(c, s, tr("settings.quality_stream"), func() {
						// The account's own setting, as YouTube Music's web
						// player has it: signed out, YouTube picks.
						a.loadAccountSettings()
						if !a.loggedIn || a.acct.Quality == 0 {
							text(c, tr("settings.quality_auto"), bodyLarge, s.OnSurfaceVariant)
							return
						}
						if v, ok := dropdown(c.Key("quality"), s, fmt.Sprint(a.acct.Quality), []option{
							// YouTube's Normal is its default, what it streams
							// at unless told otherwise: Automatic, here.
							{"2", tr("quality.auto")}, {"1", tr("quality.low")}, {"3", tr("quality.high")},
						}, tr("settings.quality_stream")); ok {
							var q int
							fmt.Sscan(v, &q)
							a.setQuality(q)
						}
					})
				})
			})

			settingsSection(c, s, tr("settings.about"), func() {
				settingsCard(c, s, func() {
					settingRow(c, s, appName+" "+appVersion, func() {
						if textButton(c, s, "GitHub").Clicked() {
							go mygo.Shell.OpenExternal(repoURL)
						}
					})
				})
			})
		})
	})
}

// lastfmSettings connects the Last.fm account, or shows it with the
// switch that scrobbles to it. Without an API account of the build's own,
// the user enters theirs first.
func (a *nativeApp) lastfmSettings(c *ui.Context, s *scheme, st config.Settings, change func(func(*config.Settings))) {
	switch {
	case st.LastfmSession != "":
		settingRow(c, s, trf("lastfm.connected", st.LastfmUser), func() {
			if textButton(c, s, tr("lastfm.disconnect")).Clicked() {
				lastfm.Disconnect()
			}
		})
		ui.Box(c).Height(1).Background(s.OutlineVariant)
		settingSwitch(c, s, tr("lastfm.scrobble"), st.Lastfm, func(v bool) {
			change(func(x *config.Settings) { x.Lastfm = v })
		})
	case lastfm.Connecting():
		settingRow(c, s, tr("lastfm.waiting"), func() {
			if textButton(c, s, tr("dialog.cancel")).Clicked() {
				lastfm.Cancel()
			}
		})
	default:
		title := tr("lastfm.not_connected")
		if e := lastfm.Err(); e != "" {
			title = e
		}
		own := !lastfmBuiltIn()
		if own && !a.lfmFilled {
			a.lfmKey, a.lfmSecret, a.lfmFilled = st.LastfmKey, st.LastfmSecret, true
		}
		key, secret := strings.TrimSpace(a.lfmKey), strings.TrimSpace(a.lfmSecret)
		settingRow(c, s, title, func() {
			b := filledButton(c, s, nil, tr("lastfm.connect")).Disabled(own && (key == "" || secret == ""))
			if b.Clicked() {
				if own {
					change(func(x *config.Settings) { x.LastfmKey, x.LastfmSecret = key, secret })
				}
				lastfm.Connect()
			}
		})
		if !own {
			return
		}
		ui.Column(c).Padding(0, 24, 16, 24).Gap(10).Children(func() {
			lastfmField(c, s, &a.lfmKey, tr("lastfm.api_key"), false)
			lastfmField(c, s, &a.lfmSecret, tr("lastfm.secret"), true)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				text(c, tr("lastfm.own_key"), bodyMedium, s.OnSurfaceVariant).Grow(1).MinWidth(0)
				if textButton(c, s, tr("lastfm.get_key")).Clicked() {
					go mygo.Shell.OpenExternal("https://www.last.fm/api/account/create")
				}
			})
		})
	}
}

// lastfmField is one line of the Last.fm API account.
func lastfmField(c *ui.Context, s *scheme, v *string, label string, secret bool) {
	ui.Row(c).Height(44).Padding(0, 14).Radius(shapeS).AlignItems(ui.Center).
		Border(1, s.Outline).Background(s.ContainerHighest).Children(func() {
		in := ui.TextInputBase(c, v).Grow(1).MinWidth(0).Placeholder(label).
			PlaceholderColor(s.OnSurfaceVariant).TextColor(s.OnSurface).FontSize(bodyLarge.size).Label(label)
		if secret {
			in.Password()
		}
	})
}

func settingsSection(c *ui.Context, s *scheme, title string, body func()) {
	text(c, title, titleSmall, s.Primary).Padding(16, 16, 6, 16)
	body()
}

// settingsCard groups settings in a card of the container color.
func settingsCard(c *ui.Context, s *scheme, body func()) {
	ui.Column(c).Radius(shapeXL).Background(s.Container).Clip().Children(body)
}

// settingRow is a setting's name, and its control at the end: no line of
// explanation under it, as each name says what it does.
func settingRow(c *ui.Context, s *scheme, title string, trailing func()) {
	ui.Row(c).MinHeight(56).Padding(8, 24).Gap(16).AlignItems(ui.Center).Children(func() {
		text(c, title, bodyLarge, s.OnSurface).Grow(1).MinWidth(0)
		if trailing != nil {
			trailing()
		}
	})
}

func settingSwitch(c *ui.Context, s *scheme, title string, on bool, set func(bool)) {
	v := on
	ui.Row(c).MinHeight(56).Padding(8, 24).Gap(16).AlignItems(ui.Center).Children(func() {
		text(c, title, bodyLarge, s.OnSurface).Grow(1).MinWidth(0)
		if m3Switch(c, s, &v, title).Changed() {
			set(v)
		}
	})
}

// ---- equalizer ------------------------------------------------------------

// equalizerPanel shows the equalizer: on or off, the presets as filter
// chips, a slider for each band and the preamp.
func equalizerPanel(c *ui.Context, s *scheme) {
	st := settings.Get()
	set := func(fn func(*config.Settings)) {
		player.SetEQ(settings.Change(fn))
	}
	ui.Column(c).Padding(0, 20, 20, 20).Gap(14).Children(func() {
		ui.Row(c).Padding(10, 16).Gap(16).Radius(shapeL).Background(s.ContainerHigh).AlignItems(ui.Center).Children(func() {
			text(c, tr("eq.use"), titleMedium, s.OnSurface).Grow(1)
			on := st.EQEnabled
			if m3Switch(c, s, &on, tr("eq.use")).Changed() {
				set(func(x *config.Settings) { x.EQEnabled = on })
			}
		})
		ui.Column(c).Gap(10).Opacity(pick(st.EQEnabled, 1, 0.38)).Children(func() {
			text(c, tr("eq.presets"), titleSmall, s.OnSurfaceVariant)
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, p := range eqPresets {
					if filterChip(c, s, tr("eq.preset."+p.ID), st.EQPreset == p.ID).Disabled(!st.EQEnabled).Clicked() {
						set(func(x *config.Settings) { x.EQPreset, x.EQGains = p.ID, p.Gains })
					}
				}
			})
			ui.Row(c).MarginTop(2).AlignItems(ui.Center).Children(func() {
				text(c, tr("eq.bands"), titleSmall, s.OnSurfaceVariant).Grow(1)
				if textButton(c, s, tr("eq.reset")).Disabled(!st.EQEnabled).Clicked() {
					set(func(x *config.Settings) { x.EQPreset, x.EQGains, x.EQPreamp = "flat", [10]float64{}, 0 })
				}
			})
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				for i := range eqBands {
					g := st.EQGains[i]
					if bandSlider(c.Key(i), s, &g, eqBands[i], !st.EQEnabled).Changed() {
						g = math.Round(g*2) / 2
						set(func(x *config.Settings) {
							x.EQGains[i] = g
							x.EQPreset = "custom"
							for _, p := range eqPresets {
								if p.Gains == x.EQGains {
									x.EQPreset = p.ID
								}
							}
						})
					}
				}
			})
			ui.Column(c).MarginTop(2).Gap(2).Children(func() {
				ui.Row(c).Children(func() {
					text(c, tr("eq.preamp"), titleSmall, s.OnSurfaceVariant).Grow(1)
					text(c, dB(st.EQPreamp), labelLarge, s.OnSurface).FontFeatures("tnum")
				})
				pre := st.EQPreamp
				if m3Slider(c.Key("preamp"), s, &pre, -12, 12, tr("eq.preamp"), 18).Disabled(!st.EQEnabled).Changed() {
					pre = math.Round(pre*2) / 2
					set(func(x *config.Settings) { x.EQPreamp = pre })
				}
			})
			text(c, tr("eq.limiter_note"), bodySmall, s.OnSurfaceVariant).Wrap()
		})
	})
}

func dB(v float64) string {
	sign := ""
	if v > 0 {
		sign = "+"
	}
	whole := int(math.Abs(v))
	frac := ""
	if math.Abs(v)-float64(whole) >= 0.5 {
		frac = ".5"
	}
	if v < 0 {
		sign = "−"
	}
	return sign + itoa(whole) + frac + " dB"
}

// bandSlider is a vertical M3 slider for a band of the equalizer, from
// -12 to +12 dB, its active track drawn from 0 dB.
func bandSlider(c *ui.Context, s *scheme, value *float64, label string, disabled bool) ui.Element {
	var sl ui.Element
	ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
		sl = ui.SliderBase(c, value, -12, 12).Vertical().Size(28, 136).PaddingY(10).Label(label + " Hz").
			FocusRing(false).Disabled(disabled)
		active := sl.Hovered() || sl.Dragging()
		halo := sl.AnimateTo("halo", b2f(active && !disabled), motionFade)
		frac := float32((*value + 12) / 24)
		sl.Draw(func(p *ui.Painter, r ui.Rect) {
			x := r.X + r.W/2
			y0, y1 := r.Y, r.Y+r.H
			at := y1 - (y1-y0)*frac
			mid := (y0 + y1) / 2
			p.Fill(ui.Rect{X: x - 2, Y: y0, W: 4, H: y1 - y0}, s.SecondaryContainer, 2)
			top, bot := min(at, mid), max(at, mid)
			p.Fill(ui.Rect{X: x - 2, Y: top, W: 4, H: bot - top}, s.Primary, 2)
			p.Fill(ui.Rect{X: x - 4, Y: mid - 1, W: 8, H: 2}, s.OnSurfaceVariant.Alpha(0.5), 1)
			if halo > 0.01 {
				hr := 18 * halo
				p.Fill(ui.Rect{X: x - hr, Y: at - hr, W: 2 * hr, H: 2 * hr}, s.Primary.Alpha(0.12), hr)
			}
			p.Fill(ui.Rect{X: x - 9, Y: at - 9, W: 18, H: 18}, s.Primary, 9)
		})
		text(c, label, labelSmall, s.OnSurfaceVariant)
	})
	return sl
}
