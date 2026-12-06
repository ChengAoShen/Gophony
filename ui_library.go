package main

import (
	"context"
	"gophony/internal/ytm"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// The library, edited: a song's menu (play next, add to the queue or to a
// playlist, remove it from the user's playlist, go to its album or
// artist, copy its link), new playlists, and albums and playlists saved
// to the library. Every change goes to YouTube Music, as its own menus
// make them, so it shows on the user's phone too.

type libraryState struct {
	// The page whose songs are listed, while its rows build: removing a
	// song names its playlist.
	listKey, listPlaylist string
	listEditable          bool

	// The user's playlists, for "Add to playlist": loaded once, on the
	// first menu that shows them, and again after one is made.
	mine        []ytm.PlaylistOption
	mineLoading bool
	mineLoaded  bool

	// The "New playlist" dialog, and the song it will hold.
	dialog     bool
	dialogName string
	dialogSong ytm.Item
	creating   bool

	// Songs saved to the library, or taken out, since their page loaded.
	inLibrary map[string]bool

	// A short message over the player bar: "Added to Chill Mix".
	notice   string
	noticeAt time.Time
}

const noticeFor = 2500 * time.Millisecond

// notify shows msg over the player bar for a moment.
func (a *nativeApp) notify(msg string) {
	a.lib.notice, a.lib.noticeAt = msg, time.Now()
	if a.win != nil {
		a.win.Invalidate()
	}
}

// update runs fn on the main thread, as a background call finishes;
// without a window, in tests, it goes to testUpdates, if they take it.
func (a *nativeApp) update(fn func()) {
	if a.win == nil {
		if a.testUpdates != nil {
			a.testUpdates <- fn
		}
		return
	}
	a.win.Update(fn)
}

// songMenu fills the menu of a song: its right-click menu and its "…".
func (a *nativeApp) songMenu(m *ui.Menu, it ytm.Item) {
	m.MaxWidth(300)
	if m.Item(tr("song.play_next")).Chosen() {
		a.p.Queue(it.VideoID, true)
		a.notify(tr("song.queued_next"))
	}
	if m.Item(tr("song.add_queue")).Chosen() {
		a.p.Queue(it.VideoID, false)
		a.notify(tr("song.queued"))
	}
	if m.Item(tr("song.radio")).Chosen() {
		// The song's radio, as YouTube Music's "Start radio" plays it.
		a.startPlaying(it.VideoID)
		a.play(`{"watchEndpoint":{"videoId":"` + it.VideoID + `","playlistId":"RDAMVM` + it.VideoID + `","params":"wAEB"}}`)
	}
	if a.loggedIn {
		m.Separator()
		if it.LibAdd != "" {
			in := it.InLibrary
			if v, ok := a.lib.inLibrary[it.VideoID]; ok {
				in = v
			}
			label, token := tr("song.save_library"), it.LibAdd
			if in {
				label, token = tr("song.remove_library"), it.LibRemove
			}
			if m.Item(label).Chosen() {
				a.setInLibrary(it.VideoID, token, !in)
			}
		}
		m.Submenu(tr("song.add_playlist"), func(sub *ui.Menu) {
			sub.MaxWidth(300)
			if sub.Item(tr("playlist.new_dots")).Chosen() {
				a.openNewPlaylist(it)
			}
			a.loadMine()
			if a.lib.mineLoading && len(a.lib.mine) == 0 {
				sub.Item(tr("page.loading")).Disabled(true)
				return
			}
			if len(a.lib.mine) > 0 {
				sub.Separator()
			}
			for _, pl := range a.lib.mine {
				if sub.Item(pl.Title).ID(pl.ID).Chosen() {
					a.addToPlaylist(pl, it)
				}
			}
		})
		if a.lib.listEditable && it.SetVideoID != "" {
			if m.Item(tr("song.remove_playlist")).Danger().Chosen() {
				a.removeFromPlaylist(a.lib.listKey, a.lib.listPlaylist, it)
			}
		}
	}
	if it.AlbumID != "" || it.ArtistID != "" {
		m.Separator()
		if it.AlbumID != "" && m.Item(tr("song.go_album")).Chosen() {
			a.openItem(ytm.Item{BrowseID: it.AlbumID})
		}
		if it.ArtistID != "" && m.Item(tr("song.go_artist")).Chosen() {
			a.openItem(ytm.Item{BrowseID: it.ArtistID, Round: true})
		}
	}
	m.Separator()
	if m.Item(tr("song.copy_link")).Chosen() {
		_ = mygo.Clipboard.Write(transfer.TextData("https://music.youtube.com/watch?v=" + it.VideoID))
		a.notify(tr("song.link_copied"))
	}
}

// loadMine loads the user's playlists, once.
func (a *nativeApp) loadMine() {
	if a.lib.mineLoaded || a.lib.mineLoading || !a.loggedIn {
		return
	}
	a.lib.mineLoading = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// Any song lists them; the marks of which hold it go unused.
		mine, err := a.api.MyPlaylists(ctx, "dQw4w9WgXcQ")
		a.update(func() {
			a.lib.mineLoading = false
			if err != nil {
				log.Println("playlists:", err)
				return
			}
			a.lib.mine, a.lib.mineLoaded = mine, true
		})
	}()
}

// forgetPlaylist drops the loaded page of a playlist, which is fetched
// again the next time it shows.
func (a *nativeApp) forgetPlaylist(id string) {
	id = ytm.BareID(id)
	for k := range a.pages {
		if strings.HasPrefix(k, "browse:VL"+id+":") || strings.HasPrefix(k, "browse:"+id+":") {
			delete(a.pages, k)
		}
	}
	if id == "LM" {
		delete(a.pages, "liked")
	}
}

func (a *nativeApp) addToPlaylist(pl ytm.PlaylistOption, it ytm.Item) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.AddToPlaylist(ctx, pl.ID, it.VideoID)
		a.update(func() {
			if err != nil {
				log.Println("add to playlist:", err)
				a.notify(tr("song.action_failed"))
				return
			}
			a.forgetPlaylist(pl.ID)
			a.notify(trf("song.added_to", pl.Title))
		})
	}()
}

// removeFromPlaylist takes a song out of the user's playlist: from the
// page at once, and from YouTube Music; it comes back if that fails.
func (a *nativeApp) removeFromPlaylist(key, playlistID string, it ytm.Item) {
	pl := a.pages[key]
	var restore func()
	if pl != nil && pl.page != nil {
		page := pl.page
		for si := range page.Sections {
			items := page.Sections[si].Items
			for ii := range items {
				if items[ii].SetVideoID == it.SetVideoID {
					old := items
					page.Sections[si].Items = append(append([]ytm.Item{}, items[:ii]...), items[ii+1:]...)
					si := si
					restore = func() { page.Sections[si].Items = old; pl.rows = nil }
					pl.rows = nil
					break
				}
			}
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.RemoveFromPlaylist(ctx, playlistID, it.VideoID, it.SetVideoID)
		a.update(func() {
			if err != nil {
				log.Println("remove from playlist:", err)
				if restore != nil {
					restore()
				}
				a.notify(tr("song.action_failed"))
				return
			}
			a.notify(tr("song.removed"))
		})
	}()
}

func (a *nativeApp) openNewPlaylist(song ytm.Item) {
	a.lib.dialog, a.lib.dialogName, a.lib.dialogSong = true, "", song
}

// createPlaylist makes the playlist the dialog names, with its song.
func (a *nativeApp) createPlaylist() {
	name := strings.TrimSpace(a.lib.dialogName)
	if name == "" || a.lib.creating {
		return
	}
	a.lib.creating = true
	var songs []string
	if a.lib.dialogSong.VideoID != "" {
		songs = []string{a.lib.dialogSong.VideoID}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := a.api.CreatePlaylist(ctx, name, songs...)
		a.update(func() {
			a.lib.creating = false
			if err != nil {
				log.Println("new playlist:", err)
				a.notify(tr("song.action_failed"))
				return
			}
			a.lib.dialog = false
			a.lib.mineLoaded = false
			a.libLoaded = false
			a.loadLibrary()
			a.notify(trf("playlist.created", name))
		})
	}()
}

// toggleSaved saves the album or playlist of h to the library, or takes it
// out: at once on the page, and back if YouTube Music says no.
func (a *nativeApp) toggleSaved(h *ytm.Header) {
	if h.PlaylistID == "" {
		return
	}
	save := !h.Saved
	h.Saved = save
	id := h.PlaylistID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.SavePlaylist(ctx, id, save)
		a.update(func() {
			if err != nil {
				log.Println("save to library:", err)
				h.Saved = !save
				a.notify(tr("song.action_failed"))
				return
			}
			a.libLoaded = false
			a.loadLibrary()
			// The Albums and Playlists pages list what is saved.
			delete(a.pages, "albums")
			delete(a.pages, "library")
			if save {
				a.notify(tr("page.saved"))
			} else {
				a.notify(tr("page.unsaved"))
			}
		})
	}()
}

// setInLibrary saves a song to the library, or takes it out.
func (a *nativeApp) setInLibrary(videoID, token string, in bool) {
	if a.lib.inLibrary == nil {
		a.lib.inLibrary = map[string]bool{}
	}
	a.lib.inLibrary[videoID] = in
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.SetInLibrary(ctx, token)
		a.update(func() {
			if err != nil {
				log.Println("library:", err)
				a.lib.inLibrary[videoID] = !in
				a.notify(tr("song.action_failed"))
				return
			}
			delete(a.pages, "songs")
			if in {
				a.notify(tr("song.saved_library"))
			} else {
				a.notify(tr("song.removed_library"))
			}
		})
	}()
}

// toggleFollowed follows the artist of h, or stops: at once on the page,
// and back if YouTube Music says no.
func (a *nativeApp) toggleFollowed(h *ytm.Header) {
	if h.ChannelID == "" {
		return
	}
	on := !h.Followed
	h.Followed = on
	id := h.ChannelID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.Follow(ctx, id, on)
		a.update(func() {
			if err != nil {
				log.Println("follow:", err)
				h.Followed = !on
				a.notify(tr("song.action_failed"))
				return
			}
			delete(a.pages, "artists")
		})
	}()
}

// newPlaylistDialog shows the "New playlist" dialog while it is open.
func (a *nativeApp) newPlaylistDialog(c *ui.Context, s *scheme) {
	if !a.lib.dialog {
		return
	}
	ui.DialogBase(c, &a.lib.dialog, func(backdrop, panel ui.Element) {
		backdrop.Background(s.Scrim.Alpha(0.32))
		panel.Width(360).Padding(24).Radius(shapeL).Background(s.ContainerHigh)
		elevation(panel, 3)
		ui.Column(c).Gap(20).Children(func() {
			text(c, tr("playlist.new"), headlineSmall, s.OnSurface)
			field := ui.Row(c).Height(48).Padding(0, 14).Radius(shapeS).AlignItems(ui.Center).
				Border(1, s.Outline).Background(s.ContainerHighest)
			field.Children(func() {
				in := ui.TextInputBase(c, &a.lib.dialogName).Grow(1).MinWidth(0).Placeholder(tr("playlist.name")).
					PlaceholderColor(s.OnSurfaceVariant).TextColor(s.OnSurface).FontSize(bodyLarge.size).
					Label(tr("playlist.name")).AutoFocus()
				if in.Submitted() {
					a.createPlaylist()
				}
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if textButton(c, s, tr("dialog.cancel")).Clicked() {
					a.lib.dialog = false
				}
				ok := filledButton(c, s, nil, tr("playlist.create")).Disabled(strings.TrimSpace(a.lib.dialogName) == "" || a.lib.creating)
				if ok.Clicked() {
					a.createPlaylist()
				}
			})
		})
	})
}

// noticeView shows the notice, centered over the player bar, fading.
func (a *nativeApp) noticeView(c *ui.Context, s *scheme, root ui.Element, bottom float32) {
	shown := a.lib.notice != "" && c.Now().Sub(a.lib.noticeAt) < noticeFor
	if shown {
		c.After(noticeFor - c.Now().Sub(a.lib.noticeAt))
	}
	t := root.AnimateTo("notice", b2f(shown), motionFade)
	if t < 0.01 {
		return
	}
	ui.Row(c.Key("notice")).Absolute().Left(0).Right(0).Bottom(bottom).Justify(ui.Center).IgnoreInput(true).
		Opacity(t).Translate(0, 8*(1-t)).Children(func() {
		pill := ui.Row(c).Padding(10, 18).Radius(999).Background(s.InverseSurface)
		elevation(pill, 2)
		pill.Children(func() {
			text(c, a.lib.notice, labelLarge, s.InverseOnSurface).SingleLine()
		})
	})
}

// songDrag is a song of the user's playlist being dragged to another
// place in it: its entry, and its row in the list.
type songDrag struct {
	SetVideoID string
	Index      int
}

// reorderable makes the row r of song it, the i-th of a playlist of the
// user's, one to drag to another place, and one to drop another on: a
// line shows where it would go, before the row as it moves up, after it
// as it moves down.
func (a *nativeApp) reorderable(r ui.Element, s *scheme, it ytm.Item, i int) {
	if !a.lib.listEditable || it.SetVideoID == "" {
		return
	}
	r.Drag(&songDrag{SetVideoID: it.SetVideoID, Index: i})
	if r.Dragging() {
		// The copy that follows the pointer is the row: opaque, raised,
		// so the rows it passes over don't show through it.
		r.Background(s.ContainerHighest)
		elevation(r, 3)
		// Where it was, faint: the copy leaves out this opacity.
		r.Opacity(0.35)
	}
	if d, ok := ui.DragOver[*songDrag](r); ok && d.SetVideoID != it.SetVideoID {
		after := d.Index < i
		col := s.Primary
		r.DrawOver(func(p *ui.Painter, b ui.Rect) {
			y := b.Y - 1.5
			if after {
				y = b.Y + b.H - 1.5
			}
			p.Fill(ui.Rect{X: b.X + 12, Y: y, W: b.W - 24, H: 3}, col, 1.5)
		})
	}
	if d, ok := ui.Drop[*songDrag](r); ok && d.SetVideoID != it.SetVideoID {
		a.moveSong(a.lib.listKey, a.lib.listPlaylist, d.SetVideoID, it.SetVideoID, d.Index < i)
	}
}

// moveSong moves the entry set of the playlist on page key next to the
// entry target: after it, or before it. The page shows it at once; it
// goes back if YouTube Music says no.
func (a *nativeApp) moveSong(key, playlistID, set, target string, after bool) {
	pl := a.pages[key]
	if pl == nil || pl.page == nil {
		return
	}
	page := pl.page
	for si := range page.Sections {
		items := page.Sections[si].Items
		from, to := -1, -1
		for k, it := range items {
			switch it.SetVideoID {
			case set:
				from = k
			case target:
				to = k
			}
		}
		if from < 0 || to < 0 {
			continue
		}
		next, successor := moveOrder(items, from, to, after, page.Continuation != "")
		old := items
		page.Sections[si].Items = next
		pl.rows = nil
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			err := a.api.MoveInPlaylist(ctx, playlistID, set, successor)
			a.update(func() {
				if err != nil {
					log.Println("move in playlist:", err)
					page.Sections[si].Items = old
					pl.rows = nil
					a.notify(tr("song.action_failed"))
				}
			})
		}()
		return
	}
}

// moveOrder moves items[from] next to items[to], after or before it, and
// returns the new order and the entry it now comes before ("" for the
// end). With more to load, nothing goes after the last song loaded, whose
// next one is not known.
func moveOrder(items []ytm.Item, from, to int, after, more bool) ([]ytm.Item, string) {
	moved := items[from]
	rest := append(append([]ytm.Item{}, items[:from]...), items[from+1:]...)
	at := to
	if from < to {
		at-- // the target moved up by one
	}
	if after {
		at++
	}
	if at == len(rest) && more {
		at--
	}
	successor := ""
	if at < len(rest) {
		successor = rest[at].SetVideoID
	}
	return append(append(append([]ytm.Item{}, rest[:at]...), moved), rest[at:]...), successor
}

// libraryLabel is how the drawer names a playlist of the library: its
// title, and, for one YouTube made (an artist's "Top songs", an album's)
// or one sharing its title with another, who made it.
func (a *nativeApp) libraryLabel(it ytm.Item) string {
	if it.Author == "" {
		return it.Title
	}
	generated := strings.HasPrefix(it.BrowseID, "VLOLAK") || strings.HasPrefix(it.BrowseID, "VLRDCLAK")
	shared := false
	for _, o := range a.library {
		if o.BrowseID != it.BrowseID && o.Title == it.Title {
			shared = true
			break
		}
	}
	if generated || shared {
		return it.Title + " · " + it.Author
	}
	return it.Title
}
