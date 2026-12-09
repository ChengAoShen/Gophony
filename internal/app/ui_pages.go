package app

import (
	"context"
	"encoding/json"
	"gophony/internal/ytm"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The pages: loading them, their rows, and their headers.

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
				a.artistLink(c, h.Strapline, titleMedium, s.OnSurface, h.StraplineID, h.Strapline)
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
