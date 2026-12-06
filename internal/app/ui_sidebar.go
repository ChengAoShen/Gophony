package app

import (
	"bytes"
	"fmt"
	"gophony/internal/lyrics"
	"gophony/internal/ytm"
	"image"
	"image/png"
	"net/url"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The window's chrome: the navigation drawer, the top bar with the search
// bar, and the account.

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
				updateCard(c, s)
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
	if f := strings.Fields(name); len(f) > 1 && !lyrics.HasCJK(name) {
		name = f[0] // "Ada Lovelace" → "Ada"; 张三 stays whole
	}
	return fmt.Sprintf(tr("home.greeting"), name)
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
