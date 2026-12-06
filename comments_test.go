package main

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
	if _, err := commentsToken(mustJSON(t, `{}`)); err != errNoComments {
		t.Fatal(err)
	}
}
