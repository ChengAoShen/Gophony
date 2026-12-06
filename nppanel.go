package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The right of Now Playing shows the lyrics or the song's comments, as
// the tabs of YouTube Music's player do. Above them: the switch between
// the two, and for the lyrics, the version shown.

// npPanelBar is the switch between lyrics and comments, and the lyrics'
// versions.
func (a *nativeApp) npPanelBar(c *ui.Context, s *scheme, snap Snapshot) {
	ui.Row(c).Height(36).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Height(32).Padding(2).Gap(2).Radius(shapeFull).Background(s.OnSurface.Alpha(0.08)).AlignItems(ui.Center).Children(func() {
			tab := func(label string, icon *ui.SVG, on bool, fn func()) {
				b := ui.ButtonBase(c).Height(28).PaddingX(12).Gap(6).Radius(shapeFull).AlignItems(ui.Center).
					Label(label).FocusRing(false).Selected(on).Transition(colorTransition)
				if on {
					b.Background(s.OnSurface.Alpha(0.16)).TextColor(s.OnSurface)
				} else {
					b.Background(layer(b, s.OnSurface.Alpha(0), s.OnSurface)).TextColor(s.OnSurface.Alpha(0.7))
				}
				b.Children(func() {
					ui.Icon(c, icon).Size(15, 15)
					ui.Text(c, label).FontSize(labelLarge.size).FontWeight(labelLarge.weight).SingleLine()
				})
				if b.Clicked() {
					fn()
				}
			}
			tab(tr("np.lyrics"), iconLyrics, !a.npComments, func() { a.npComments = false })
			tab(tr("np.comments"), iconComment, a.npComments, func() { a.npComments = true })
		})
		ui.Spacer(c)
		if a.npComments || snap.Title == "" || snap.Ad {
			return
		}
		l := a.lyricsFor(c, snap)
		if l.loading {
			return
		}
		label := tr("lyrics.auto")
		if l.chosen > 0 && l.chosen <= len(l.versions) {
			label = a.versionName(l, l.chosen-1)
		}
		b := ui.ButtonBase(c).Height(28).PaddingX(10).Gap(4).Radius(shapeFull).AlignItems(ui.Center).
			Label(tr("lyrics.version")).FocusRing(false).Transition(colorTransition).TextColor(s.OnSurface.Alpha(0.75))
		b.Background(layer(b, s.OnSurface.Alpha(0), s.OnSurface))
		b.Children(func() {
			ui.Text(c, label).FontSize(labelLarge.size).FontWeight(labelLarge.weight).SingleLine().MaxWidth(220).Ellipsis("…")
			ui.Icon(c, iconExpandMore).Size(16, 16)
		})
		if b.Hovered() || b.Pressed() {
			a.loadLyricsVersions(l)
		}
		b.PopoverMenuButton(func(m *ui.Menu) { a.lyricsMenu(m, l) })
	})
}

// versionName names version i of l: where it comes from, and how.
func (a *nativeApp) versionName(l *lyricsLoad, i int) string {
	v := l.versions[i]
	switch {
	case v.Lyrics.Source != "LRCLIB":
		return "YouTube Music"
	case v.Romanized:
		return trf("lyrics.version_n", i+1) + " · " + tr("lyrics.romanized")
	default:
		return trf("lyrics.version_n", i+1)
	}
}

// lyricsMenu lists the lyrics' versions: the one chosen for the user, then
// each, with a line of it.
func (a *nativeApp) lyricsMenu(m *ui.Menu, l *lyricsLoad) {
	m.MaxWidth(360)
	a.loadLyricsVersions(l)
	if m.Item(tr("lyrics.auto")).Subtitle(tr("lyrics.auto_sub")).Radio(l.chosen == 0).Chosen() {
		l.chosen, l.lyrics = 0, l.auto
		invalidateMini()
	}
	switch {
	case l.versionsLoading:
		m.Item(tr("page.loading")).Disabled(true)
		return
	case l.versionsFailed:
		m.Item(tr("lyrics.versions_failed")).Disabled(true)
		return
	case len(l.versions) == 0:
		return
	}
	m.Separator()
	for i, v := range l.versions {
		sub := tr("lyrics.plain")
		if v.Lyrics.Synced {
			sub = tr("lyrics.synced")
		}
		if v.Preview != "" {
			sub = v.Preview + " · " + sub
		}
		if m.Item(a.versionName(l, i)).Subtitle(sub).Radio(l.chosen == i+1).Chosen() {
			l.chosen, l.lyrics = i+1, v.Lyrics
			invalidateMini()
		}
	}
}

// loadLyricsVersions fetches the versions of l's track, once.
func (a *nativeApp) loadLyricsVersions(l *lyricsLoad) {
	if l.versions != nil || l.versionsLoading || l.versionsFailed {
		return
	}
	l.versionsLoading = true
	track := l.track
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		vs, err := lyricsVersions(ctx, a.api, track)
		a.update(func() {
			l.versionsLoading = false
			if err != nil && err != errNoLyrics {
				l.versionsFailed = true
				return
			}
			if vs == nil {
				vs = []LyricsVersion{}
			}
			l.versions = vs
		})
	}()
}

// ---- comments -------------------------------------------------------------

// commentsState is the comments of the song in Now Playing.
type commentsState struct {
	video   string
	count   string
	items   []Comment
	next    string
	loading bool // the first page or the next one
	err     error
	list    ui.ListState
	replies map[string]*repliesState // by comment
}

// repliesState is the replies to a comment, shown under it once opened.
type repliesState struct {
	items   []Comment
	next    string
	loading bool
	failed  bool
}

// commentRow is a row of the comments' list.
type commentRow struct {
	kind    int // commentTop, commentReply, commentMoreReplies, commentLoading
	comment Comment
	parent  string
}

const (
	commentTop = iota
	commentReply
	commentMoreReplies
	commentRepliesLoading
	commentLoading
)

// commentsFor is the comments of video, starting to fetch them.
func (a *nativeApp) commentsFor(video string) *commentsState {
	cs := a.comments
	if cs != nil && cs.video == video {
		return cs
	}
	cs = &commentsState{video: video, loading: true, replies: map[string]*repliesState{}}
	a.comments = cs
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		tok, err := a.api.CommentsToken(ctx, video)
		var page *CommentPage
		if err == nil {
			page, err = a.api.Comments(ctx, tok)
		}
		a.update(func() {
			cs.loading = false
			if err != nil {
				cs.err = err
				return
			}
			cs.count, cs.items, cs.next = page.Count, page.Comments, page.Next
		})
	}()
	return cs
}

// moreComments fetches the next page of comments.
func (a *nativeApp) moreComments(cs *commentsState) {
	if cs.loading || cs.next == "" || cs.err != nil {
		return
	}
	cs.loading = true
	tok := cs.next
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		page, err := a.api.Comments(ctx, tok)
		a.update(func() {
			cs.loading = false
			if err != nil {
				cs.next = "" // stop asking on every frame; reopening tries again
				return
			}
			cs.items = append(cs.items, page.Comments...)
			cs.next = page.Next
		})
	}()
}

// loadReplies fetches the replies to a comment, or their next page.
func (a *nativeApp) loadReplies(cs *commentsState, id, tok string) {
	rs := cs.replies[id]
	if rs == nil {
		rs = &repliesState{}
		cs.replies[id] = rs
	}
	if rs.loading || tok == "" {
		return
	}
	rs.loading, rs.failed = true, false
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		page, err := a.api.Comments(ctx, tok)
		a.update(func() {
			rs.loading = false
			if err != nil {
				rs.failed = true
				return
			}
			rs.items = append(rs.items, page.Comments...)
			rs.next = page.Next
		})
	}()
}

// commentRows lays the comments out as rows: each comment, its replies
// once opened, and a spinner while more come.
func (cs *commentsState) rows() []commentRow {
	rows := make([]commentRow, 0, len(cs.items)+1)
	for _, cm := range cs.items {
		rows = append(rows, commentRow{kind: commentTop, comment: cm})
		rs := cs.replies[cm.ID]
		if rs == nil {
			continue
		}
		for _, r := range rs.items {
			rows = append(rows, commentRow{kind: commentReply, comment: r, parent: cm.ID})
		}
		switch {
		case rs.loading:
			rows = append(rows, commentRow{kind: commentRepliesLoading, parent: cm.ID})
		case rs.next != "":
			rows = append(rows, commentRow{kind: commentMoreReplies, parent: cm.ID})
		}
	}
	if cs.next != "" || cs.loading && len(cs.items) > 0 {
		rows = append(rows, commentRow{kind: commentLoading})
	}
	return rows
}

func (a *nativeApp) commentsView(c *ui.Context, s *scheme, snap Snapshot) {
	if snap.VideoID == "" || snap.Ad {
		lyricsMessage(c, s, lyricsLarge, tr("np.comments_empty"))
		return
	}
	cs := a.commentsFor(snap.VideoID)
	switch {
	case cs.loading && len(cs.items) == 0:
		ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c).Size(36, 36).TextColor(s.Primary) })
		return
	case cs.err == errNoComments:
		lyricsMessage(c, s, lyricsLarge, tr("np.comments_off"))
		return
	case cs.err != nil:
		ui.Column(c).Grow(1).Center().Gap(16).Children(func() {
			text(c, tr("np.comments_failed"), titleMedium, s.OnSurfaceVariant)
			if tonalButton(c, s, iconRestore, tr("page.try_again")).Clicked() {
				a.comments = nil
			}
		})
		return
	case len(cs.items) == 0:
		lyricsMessage(c, s, lyricsLarge, tr("np.comments_none"))
		return
	}
	if cs.count != "" {
		text(c, cs.count, titleSmall, s.OnSurfaceVariant).PaddingX(4)
	}
	rows := cs.rows()
	ui.List(c.Key("comments:"+cs.video), &cs.list, len(rows), func(i int) {
		r := rows[i]
		if i >= len(rows)-3 {
			a.moreComments(cs)
		}
		switch r.kind {
		case commentTop, commentReply:
			a.commentRow(c, s, cs, r)
		case commentMoreReplies:
			ui.Row(c).Padding(0, 0, 8, 52).Children(func() {
				if textButton(c, s, tr("np.more_replies")).Clicked() {
					a.loadReplies(cs, r.parent, cs.replies[r.parent].next)
				}
			})
		case commentRepliesLoading:
			ui.Row(c).Padding(4, 0, 12, 52).Children(func() { ui.Spinner(c).Size(20, 20).TextColor(s.Primary) })
		case commentLoading:
			ui.Row(c).Padding(12).Justify(ui.Center).Children(func() { ui.Spinner(c).Size(24, 24).TextColor(s.Primary) })
		}
	}).Grow(1).MinHeight(0)
}

// commentRow is a comment: its author's photo, name and when, the words,
// the likes and the replies to open.
func (a *nativeApp) commentRow(c *ui.Context, s *scheme, cs *commentsState, r commentRow) {
	cm := r.comment
	size, left := float32(36), float32(4)
	if r.kind == commentReply {
		size, left = 26, 52
	}
	ui.Row(c).Padding(10, 8, 10, left).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Box(c).Size(size, size).Shrink(0).Radius(shapeFull).Background(s.OnSurface.Alpha(0.12)).Clip().Children(func() {
			if cm.Avatar != "" {
				netimage.Image(c.Key(cm.Avatar), cm.Avatar, netimage.Options{MaxSide: int(3 * size)}).Size(size, size).Fit(ui.Cover)
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				name := text(c, cm.Author, labelLarge, s.OnSurface).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
				if cm.Creator {
					name.Padding(1, 8).Radius(shapeFull).Background(s.OnSurface.Alpha(0.16))
				}
				if cm.Verified {
					ui.Icon(c, iconCheck).Size(14, 14).TextColor(s.OnSurfaceVariant)
				}
				text(c, cm.Published, labelMedium, s.OnSurfaceVariant).SingleLine().Shrink(0)
			})
			text(c, cm.Text, bodyLarge, s.OnSurface.Alpha(0.92)).FillWidth()
			ui.Row(c).Gap(16).AlignItems(ui.Center).MarginTop(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconThumbUp).Size(15, 15).TextColor(s.OnSurfaceVariant)
					if cm.Likes != "" {
						text(c, cm.Likes, labelMedium, s.OnSurfaceVariant)
					}
				})
				if cm.Hearted {
					hb := ui.Row(c).Gap(4).AlignItems(ui.Center)
					if cm.HeartedBy != "" {
						hb.Tooltip(cm.HeartedBy)
					}
					hb.Children(func() { ui.Icon(c, iconHeartOn).Size(15, 15).TextColor(s.Primary) })
				}
				if r.kind == commentTop && cm.Replies != "" {
					rs := cs.replies[cm.ID]
					open := rs != nil
					label := trf("np.replies", cm.Replies)
					if open {
						label = tr("np.hide_replies")
					}
					if textButton(c, s, label).Clicked() {
						if open {
							delete(cs.replies, cm.ID)
						} else {
							a.loadReplies(cs, cm.ID, cm.RepliesToken)
						}
					}
				}
			})
		})
	})
}
