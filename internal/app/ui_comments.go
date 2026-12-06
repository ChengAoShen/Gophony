package app

import (
	"context"
	"gophony/internal/lyrics"
	"gophony/internal/ytm"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// Above Now Playing's lyrics: the version of them shown, and the button
// that shows the song's comments in their place, until closed.

// lyricsVersionBar is the menu of the lyrics' versions and the comments'
// button, on the right above the lyrics.
func (a *nativeApp) lyricsVersionBar(c *ui.Context, s *scheme, snap Snapshot) {
	ui.Row(c).Height(32).Gap(4).AlignItems(ui.Center).Justify(ui.End).Children(func() {
		if snap.Title == "" || snap.Ad {
			return
		}
		if l := a.lyricsFor(c, snap); !l.loading {
			a.lyricsVersionButton(c, s, l)
		}
		if dockIconButton(c, s, iconComment, tr("np.comments"), a.npComments, 32, 18).Clicked() {
			a.npComments = !a.npComments
		}
	})
}

// commentsColumn is the song's comments in the lyrics' place: their count,
// the button that brings the lyrics back, and the list.
func (a *nativeApp) commentsColumn(c *ui.Context, s *scheme, snap Snapshot) {
	col := ui.Column(c.Key("np-comments")).Grow(1).MinWidth(0).
		Radius(shapePane).Background(s.OnSurface.Alpha(0.06)).Border(1, s.OnSurface.Alpha(0.08)).Clip()
	t := col.AnimateTo("open", 1, motionPanel)
	col.Opacity(t).Translate(0, 16*(1-t))
	col.Children(func() {
		title := tr("np.comments")
		if cs := a.comments; cs != nil && cs.video == snap.VideoID && cs.count != "" {
			title = cs.count
		}
		ui.Row(c).Height(52).Padding(0, 10, 0, 18).AlignItems(ui.Center).Children(func() {
			text(c, title, titleMedium, s.OnSurface).FontWeight(600).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			if dockIconButton(c, s, iconClose, tr("player.close"), false, 32, 18).Clicked() {
				a.npComments = false
			}
		})
		ui.Box(c).Height(1).Background(s.OnSurface.Alpha(0.08))
		a.commentsView(c, s, snap)
		a.commentComposer(c, s, snap)
	})
}

// commentComposer is the box at the foot of the comments where the user
// writes a comment, or a reply to the one they chose; signed out, the way
// to sign in.
func (a *nativeApp) commentComposer(c *ui.Context, s *scheme, snap Snapshot) {
	cs := a.comments
	if cs == nil || cs.video != snap.VideoID || cs.loading && len(cs.items) == 0 || cs.err != nil {
		return
	}
	if cs.postParams == "" {
		if !cs.signInToPost {
			return // comments the user cannot add to
		}
		ui.Box(c).Height(1).Background(s.OnSurface.Alpha(0.08))
		ui.Row(c).Padding(10, 14, 12, 18).Gap(12).AlignItems(ui.Center).Children(func() {
			text(c, tr("np.sign_in_to_comment"), bodyMedium, s.OnSurfaceVariant).Grow(1).MinWidth(0)
			if textButton(c, s, tr("nav.signin")).Clicked() {
				signIn()
			}
		})
		return
	}
	ui.Box(c).Height(1).Background(s.OnSurface.Alpha(0.08))
	ui.Column(c).Padding(8, 12, 12, 12).Gap(6).Children(func() {
		if rt := cs.replyTo; rt != nil {
			ui.Row(c).PaddingX(6).Gap(4).AlignItems(ui.Center).Children(func() {
				text(c, trf("np.replying_to", rt.author), labelMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if dockIconButton(c, s, iconClose, tr("np.cancel_reply"), false, 24, 14).Clicked() {
					cs.replyTo = nil
				}
			})
		}
		if cs.postFailed {
			text(c, tr("np.comment_failed"), labelMedium, s.Primary).PaddingX(6)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			box := ui.Row(c).Grow(1).MinWidth(0).Height(40).Padding(0, 14).Radius(shapeFull).AlignItems(ui.Center).
				Background(s.OnSurface.Alpha(0.08))
			box.Children(func() {
				placeholder := tr("np.add_comment")
				if cs.replyTo != nil {
					placeholder = tr("np.add_reply")
				}
				in := ui.TextInputBase(c.Key("comment-draft"), &cs.draft).Grow(1).MinWidth(0).Placeholder(placeholder).
					PlaceholderColor(s.OnSurfaceVariant).TextColor(s.OnSurface).FontSize(bodyMedium.size).Label(placeholder).
					Disabled(cs.posting)
				if in.Submitted() {
					a.postComment(cs)
				}
			})
			if cs.posting {
				ui.Box(c).Size(36, 36).Center().Children(func() { ui.Spinner(c).Size(18, 18).TextColor(s.Primary) })
			} else if dockIconButton(c, s, iconSend, tr("np.post_comment"), strings.TrimSpace(cs.draft) != "", 36, 20).
				Disabled(strings.TrimSpace(cs.draft) == "").Clicked() {
				a.postComment(cs)
			}
		})
	})
}

// postComment posts what the user typed, as a comment or the reply they
// chose, and shows it once YouTube took it: a comment first in the list,
// a reply under its thread.
func (a *nativeApp) postComment(cs *commentsState) {
	words := strings.TrimSpace(cs.draft)
	if words == "" || cs.posting {
		return
	}
	rt := cs.replyTo
	cs.posting, cs.postFailed = true, false
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var cm ytm.Comment
		var err error
		if rt != nil {
			cm, err = a.api.PostReply(ctx, rt.params, words)
		} else {
			cm, err = a.api.PostComment(ctx, cs.postParams, words)
		}
		a.update(func() {
			cs.posting = false
			if err != nil {
				log.Println("comments: post:", err)
				cs.postFailed = true
				return
			}
			if cm.Text == "" {
				// Posted, in a shape not read: show what was typed.
				cm = ytm.Comment{Text: words, Author: a.account.Name, Avatar: a.account.Photo, Published: tr("np.just_now")}
			}
			cs.draft, cs.replyTo = "", nil
			if rt == nil {
				cs.items = append([]ytm.Comment{cm}, cs.items...)
				cs.list.ScrollTo(0, ui.Start)
				return
			}
			rs := cs.replies[rt.thread]
			if rs == nil {
				rs = &repliesState{}
				cs.replies[rt.thread] = rs
			}
			rs.items = append(rs.items, cm)
		})
	}()
}

// lyricsVersionButton opens the menu of l's versions.
func (a *nativeApp) lyricsVersionButton(c *ui.Context, s *scheme, l *lyricsLoad) {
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
		vs, err := lyrics.Versions(ctx, a.api, track.lyricsTrack())
		a.update(func() {
			l.versionsLoading = false
			if err != nil && err != lyrics.ErrNotFound {
				l.versionsFailed = true
				return
			}
			if vs == nil {
				vs = []lyrics.Version{}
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
	items   []ytm.Comment
	next    string
	loading bool // the first page or the next one
	err     error
	list    ui.ListState
	replies map[string]*repliesState // by comment

	// Posting, signed in: the params of a comment, the words typed, the
	// comment they reply to (nil for a comment of the user's own), and
	// whether they are on their way.
	postParams   string
	signInToPost bool
	draft        string
	replyTo      *replyTarget
	posting      bool
	postFailed   bool
}

// replyTarget is the comment a reply answers, and the thread it goes in.
type replyTarget struct {
	thread string // the top comment's ID
	author string
	params string
}

// repliesState is the replies to a comment, shown under it once opened.
type repliesState struct {
	items   []ytm.Comment
	next    string
	loading bool
	failed  bool
}

// commentRow is a row of the comments' list.
type commentRow struct {
	kind    int // commentTop, commentReply, commentMoreReplies, commentLoading
	comment ytm.Comment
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
		var page *ytm.CommentPage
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
			cs.postParams, cs.signInToPost = page.PostParams, page.SignInToPost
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

// commentsMessage says why there are no comments to show, in the sheet.
func commentsMessage(c *ui.Context, s *scheme, msg string) {
	ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
		text(c, msg, bodyLarge, s.OnSurfaceVariant).TextAlign(ui.Center)
	})
}

// commentsView is the comments sheet's list.
func (a *nativeApp) commentsView(c *ui.Context, s *scheme, snap Snapshot) {
	if snap.VideoID == "" || snap.Ad {
		commentsMessage(c, s, tr("np.comments_empty"))
		return
	}
	cs := a.commentsFor(snap.VideoID)
	switch {
	case cs.loading && len(cs.items) == 0:
		ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c).Size(36, 36).TextColor(s.Primary) })
		return
	case cs.err == ytm.ErrNoComments:
		commentsMessage(c, s, tr("np.comments_off"))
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
		commentsMessage(c, s, tr("np.comments_none"))
		return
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
	}).Grow(1).MinHeight(0).PaddingX(8)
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
				if cm.ReplyParams != "" {
					if textButton(c, s, tr("np.reply")).Clicked() {
						thread := cm.ID
						if r.kind == commentReply {
							thread = r.parent
						}
						cs.replyTo = &replyTarget{thread: thread, author: cm.Author, params: cm.ReplyParams}
					}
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
