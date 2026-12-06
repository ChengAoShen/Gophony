package ytm

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func loadJSON(t *testing.T, path string) obj {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var o obj
	if err := json.Unmarshal(b, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

// A song's comments, as YouTube Music's Comments tab gets them: the
// count, the comments with their authors, likes and replies, and what
// fetches more.
func TestParseComments(t *testing.T) {
	p := parseComments(loadJSON(t, "testdata/comments.json"))
	if !strings.Contains(p.Count, "Comments") || len(p.Comments) < 10 || p.Next == "" {
		t.Fatalf("count %q, %d comments, next %q", p.Count, len(p.Comments), p.Next)
	}
	c := p.Comments[0]
	if c.Author == "" || c.Text == "" || c.Published == "" || c.Avatar == "" || c.Likes == "" || c.Replies == "" || c.RepliesToken == "" {
		t.Fatalf("first comment %+v", c)
	}
	r := parseComments(loadJSON(t, "testdata/comment_replies.json"))
	if len(r.Comments) == 0 || r.Comments[0].Text == "" || r.Comments[0].RepliesToken != "" {
		t.Fatalf("replies %+v", r)
	}
	t.Logf("%s; first: %s (%s, %s likes, %s replies); %d replies, next %v", p.Count, c.Author, c.Published, c.Likes, c.Replies, len(r.Comments), r.Next != "")
	t.Logf("tokens: next %q… replies %q…", p.Next[:20], c.RepliesToken[:20])
}

// The Comments tab is found by what it holds, not by its title.
func TestCommentsToken(t *testing.T) {
	next := mustJSON(t, `{"contents":{"singleColumnMusicWatchNextResultsRenderer":{"tabbedRenderer":{"watchNextTabbedResultsRenderer":{"tabs":[
		{"tabRenderer":{"title":"A seguir","content":{"musicQueueRenderer":{}}}},
		{"tabRenderer":{"title":"Letra","endpoint":{"browseEndpoint":{"browseId":"MPLYt_x"}}}},
		{"tabRenderer":{"title":"Comentários","content":{"sectionListRenderer":{"continuations":[{"reloadContinuationData":{"continuation":"TOK"}}]}}}}]}}}}}`)
	if tok, err := commentsToken(next); err != nil || tok != "TOK" {
		t.Fatalf("%q %v", tok, err)
	}
	if _, err := commentsToken(mustJSON(t, `{}`)); err != ErrNoComments {
		t.Fatal(err)
	}
}

// Signed out, the comment box asks to sign in, and nothing can be posted.
func TestCommentsSignedOutCannotPost(t *testing.T) {
	p := parseComments(loadJSON(t, "testdata/comments.json"))
	if p.PostParams != "" || !p.SignInToPost {
		t.Fatalf("post params %q, sign in %v", p.PostParams, p.SignInToPost)
	}
	for _, c := range p.Comments {
		if c.ReplyParams != "" {
			t.Fatalf("reply params signed out: %+v", c)
		}
	}
}

// Signed in, the comment box and each comment's Reply carry what posts:
// the header's createCommentEndpoint, the toolbar's reply dialog.
func TestCommentsSignedInPostParams(t *testing.T) {
	res := mustJSON(t, `{
		"onResponseReceivedEndpoints": [{"reloadContinuationItemsCommand": {"continuationItems": [
			{"commentsHeaderRenderer": {"countText": {"runs": [{"text": "3 Comments"}]},
				"createRenderer": {"commentSimpleboxRenderer": {"submitButton": {"buttonRenderer": {"serviceEndpoint": {"createCommentEndpoint": {"createCommentParams": "P1"}}}}}}}},
			{"commentThreadRenderer": {"commentViewModel": {"commentViewModel": {"commentKey": "c1", "toolbarSurfaceKey": "s1"}}}}
		]}}],
		"frameworkUpdates": {"entityBatchUpdate": {"mutations": [
			{"entityKey": "c1", "payload": {"commentEntityPayload": {"properties": {"commentId": "id1", "content": {"content": "Hello"}}, "author": {"displayName": "@a"}}}},
			{"entityKey": "s1", "payload": {"engagementToolbarSurfaceEntityPayload": {"replyCommand": {"innertubeCommand": {"createCommentReplyDialogEndpoint": {"dialog": {"commentReplyDialogRenderer": {"replyButton": {"buttonRenderer": {"serviceEndpoint": {"createCommentReplyEndpoint": {"createReplyParams": "R1"}}}}}}}}}}}}
		]}}
	}`)
	p := parseComments(res)
	if p.PostParams != "P1" || p.SignInToPost || len(p.Comments) != 1 || p.Comments[0].ReplyParams != "R1" {
		t.Fatalf("page %+v", p)
	}
}

// The answer to a post shows the comment as it is now on YouTube; one
// without the action was not posted.
func TestPostedComment(t *testing.T) {
	res := mustJSON(t, `{
		"actions": [{"createCommentAction": {"contents": {"commentThreadRenderer": {"commentViewModel": {"commentViewModel": {"commentKey": "c9"}}}}}}],
		"frameworkUpdates": {"entityBatchUpdate": {"mutations": [
			{"entityKey": "c9", "payload": {"commentEntityPayload": {"properties": {"commentId": "new", "content": {"content": "Mine"}, "publishedTime": "now"}, "author": {"displayName": "@me"}}}}
		]}}
	}`)
	c, err := postedComment(res, "createCommentAction")
	if err != nil || c.ID != "new" || c.Text != "Mine" || c.Author != "@me" {
		t.Fatalf("posted %+v, %v", c, err)
	}
	if _, err := postedComment(mustJSON(t, `{"actions": []}`), "createCommentAction"); err != ErrNotPosted {
		t.Fatalf("err = %v", err)
	}
}
