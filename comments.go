package main

import (
	"context"
	"errors"
)

// Comments are a song's YouTube comments, as YouTube Music's web player
// shows them in its Comments tab: read only, newest replies on demand.

// Comment is one comment, or a reply.
type Comment struct {
	ID        string
	Author    string
	Avatar    string
	Text      string
	Published string // "7 years ago", in the app's language
	Likes     string // "572K"; empty for none
	Replies   string // "745"; empty for none
	Creator   bool   // by the channel of the video
	Verified  bool
	Hearted   bool   // the creator hearted it
	HeartedBy string // "❤ by @RickAstleyYT"

	RepliesToken string // fetches the first replies
}

// CommentPage is a page of comments or of replies.
type CommentPage struct {
	Count    string // "2,463,130 Comments", on the first page
	Comments []Comment
	Next     string // fetches the next page
}

var errNoComments = errors.New("comments are off for this song")

// CommentsToken is what fetches the first comments of a video: the
// continuation of the Comments tab of its watch page.
func (a *API) CommentsToken(ctx context.Context, videoID string) (string, error) {
	next, err := a.call(ctx, "next", map[string]any{"videoId": videoID})
	if err != nil {
		return "", err
	}
	return commentsToken(next)
}

func commentsToken(next obj) (string, error) {
	tabs := list(find(next, "watchNextTabbedResultsRenderer"), "tabs")
	for _, t := range tabs {
		// The Comments tab is the one whose content is a list to reload,
		// in any language its title is in.
		tok := str(get(t, "tabRenderer", "content", "sectionListRenderer", "continuations", 0), "reloadContinuationData", "continuation")
		if tok != "" {
			return tok, nil
		}
	}
	return "", errNoComments
}

// Comments fetches the page of comments or replies token names.
func (a *API) Comments(ctx context.Context, token string) (*CommentPage, error) {
	res, err := a.call(ctx, "next", map[string]any{"continuation": token})
	if err != nil {
		return nil, err
	}
	return parseComments(res), nil
}

func parseComments(res obj) *CommentPage {
	// The comments' words, authors and counts are entities, apart from
	// the list, which names them by key.
	ents := map[string]obj{}
	for _, m := range list(res, "frameworkUpdates", "entityBatchUpdate", "mutations") {
		if p, ok := get(m, "payload").(obj); ok {
			for _, v := range p {
				if e, ok := v.(obj); ok {
					ents[str(m, "entityKey")] = e
				}
			}
		}
	}
	page := &CommentPage{}
	for _, ep := range list(res, "onResponseReceivedEndpoints") {
		items := list(ep, "reloadContinuationItemsCommand", "continuationItems")
		if items == nil {
			items = list(ep, "appendContinuationItemsAction", "continuationItems")
		}
		for _, it := range items {
			switch {
			case get(it, "commentsHeaderRenderer") != nil:
				page.Count = runs(get(it, "commentsHeaderRenderer", "countText"))
			case get(it, "commentThreadRenderer") != nil:
				th := get(it, "commentThreadRenderer")
				if c, ok := commentOf(get(th, "commentViewModel", "commentViewModel"), ents); ok {
					if c.Replies != "" {
						c.RepliesToken = continuationToken(get(th, "replies"))
					}
					page.Comments = append(page.Comments, c)
				}
			case get(it, "commentViewModel") != nil:
				// A reply.
				if c, ok := commentOf(get(it, "commentViewModel"), ents); ok {
					page.Comments = append(page.Comments, c)
				}
			case get(it, "continuationItemRenderer") != nil:
				page.Next = continuationToken(it)
			}
		}
	}
	return page
}

// commentOf is the comment vm shows, from its entities.
func commentOf(vm any, ents map[string]obj) (Comment, bool) {
	e := ents[str(vm, "commentKey")]
	if e == nil {
		return Comment{}, false
	}
	c := Comment{
		ID:        str(e, "properties", "commentId"),
		Text:      str(e, "properties", "content", "content"),
		Published: str(e, "properties", "publishedTime"),
		Author:    str(e, "author", "displayName"),
		Avatar:    str(e, "author", "avatarThumbnailUrl"),
		Likes:     str(e, "toolbar", "likeCountNotliked"),
		Replies:   str(e, "toolbar", "replyCount"),
	}
	c.Creator, _ = get(e, "author", "isCreator").(bool)
	c.Verified, _ = get(e, "author", "isVerified").(bool)
	if st := ents[str(vm, "toolbarStateKey")]; str(st, "heartState") == "TOOLBAR_HEART_STATE_HEARTED" {
		c.Hearted = true
		c.HeartedBy = str(e, "toolbar", "heartActiveTooltip")
	}
	if c.Likes == "0" {
		c.Likes = ""
	}
	if c.Replies == "0" {
		c.Replies = ""
	}
	return c, c.Text != "" || c.Author != ""
}

// continuationToken is the first continuation command's token under o.
func continuationToken(o any) string {
	if cc, ok := find(o, "continuationCommand").(obj); ok {
		return str(cc, "token")
	}
	return ""
}
