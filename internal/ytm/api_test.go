package ytm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestParsePageSynthetic(t *testing.T) {
	raw := `{
		"header": {
			"musicResponsiveHeaderRenderer": {
				"title": {"runs": [{"text": "Afterglow"}]},
				"subtitle": {"runs": [{"text": "Album"}, {"text": " • "}, {"text": "2026"}]},
				"secondSubtitle": {"runs": [{"text": "10 songs • 36 minutes"}]},
				"thumbnail": {"musicThumbnailRenderer": {"thumbnail": {"thumbnails": [{"url": "https://lh3.googleusercontent.com/cover=w120-h120"}]}}}
			}
		},
		"contents": {
			"singleColumnBrowseResultsRenderer": {
				"tabs": [{
					"tabRenderer": {
						"content": {
							"sectionListRenderer": {
								"contents": [{
									"musicShelfRenderer": {
										"title": {"runs": [{"text": "Songs"}]},
										"contents": [{
											"musicResponsiveListItemRenderer": {
												"playlistItemData": {"videoId": "vid123"},
												"flexColumns": [
													{"musicResponsiveListItemFlexColumnRenderer": {"text": {"runs": [{"text": "Neon Avenue"}]}}},
													{"musicResponsiveListItemFlexColumnRenderer": {"text": {"runs": [{"text": "The Night Gophers"}]}}}
												],
												"fixedColumns": [
													{"musicResponsiveListItemFixedColumnRenderer": {"text": {"runs": [{"text": "4:04"}]}}}
												]
											}
										}]
									}
								}],
								"continuations": [{"nextContinuationData": {"continuation": "tok_next"}}]
							}
						}
					}
				}]
			}
		}
	}`
	var j obj
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		t.Fatal(err)
	}
	p := ParsePage(j)
	if p.Header == nil || p.Header.Title != "Afterglow" || p.Header.Subtitle != "Album • 2026" {
		t.Fatalf("unexpected header: %+v", p.Header)
	}
	if p.Continuation != "tok_next" {
		t.Fatalf("expected continuation tok_next, got %q", p.Continuation)
	}
	if len(p.Sections) != 1 || len(p.Sections[0].Items) != 1 {
		t.Fatalf("unexpected sections: %+v", p.Sections)
	}
	it := p.Sections[0].Items[0]
	if it.Title != "Neon Avenue" || it.VideoID != "vid123" || it.Duration != "4:04" {
		t.Fatalf("unexpected item: %+v", it)
	}
}

// TestParseSamples parses responses saved from YouTube Music:
// GOPHONY_SAMPLES=<dir with home.json, album.json…> go test -run Parse -v
func TestParseSamples(t *testing.T) {
	dir := os.Getenv("GOPHONY_SAMPLES")
	if dir == "" {
		t.Skip("set GOPHONY_SAMPLES")
	}
	for _, n := range []string{"home", "album", "playlist", "artist", "search"} {
		data, err := os.ReadFile(filepath.Join(dir, n+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var j obj
		if err := json.Unmarshal(data, &j); err != nil {
			t.Fatal(err)
		}
		p := ParsePage(j)
		if p.Header != nil {
			t.Logf("%s header: %q / %q / %q / %q thumb=%v play=%v banner=%v", n, p.Header.Title, p.Header.Strapline, p.Header.Subtitle, p.Header.Second, p.Header.Thumb != "", p.Header.Play != "", p.Header.Banner)
		}
		for _, s := range p.Sections {
			first := s.Items[0]
			t.Logf("%s [%d] %q (%d) first=%q sub=%q dur=%q vid=%q browse=%q type=%q play=%v", n, s.Kind, s.Title, len(s.Items), first.Title, first.Subtitle, first.Duration, first.VideoID, first.BrowseID, first.PageType, first.Play != "")
		}
		if len(p.Sections) == 0 {
			t.Errorf("%s: no sections", n)
		}
	}
}

func TestParseAccountSettings(t *testing.T) {
	// The shape of account/get_setting's answer, cut to the audio quality.
	raw := `{"items":[{"settingSingleOptionMenuRenderer":{"title":{"runs":[{"text":"Audio quality"}]},"items":[
	{"settingMenuItemRenderer":{"name":"Normal","value":"2","selected":false,"updateServiceEndpoint":{"setSettingEndpoint":{"settingItemId":"304","intValue":"2"}}}},
	{"settingMenuItemRenderer":{"name":"Low","value":"1","selected":false,"updateServiceEndpoint":{"setSettingEndpoint":{"settingItemId":"304","intValue":"1"}}}},
	{"settingMenuItemRenderer":{"name":"High","value":"3","selected":true,"updateServiceEndpoint":{"setSettingEndpoint":{"settingItemId":"304","intValue":"3"}}}}]}},
	{"settingBooleanRenderer":{"itemId":"MUSIC_SHOW_YT_LIKES","enabled":true}},
	{"settingSingleOptionMenuRenderer":{"title":{"runs":[{"text":"Language"}]},"items":[
	{"settingMenuItemRenderer":{"name":"English","value":"1","selected":true,"updateServiceEndpoint":{"setSettingEndpoint":{"settingItemId":"1"}}}}]}}]}`
	var j map[string]any
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		t.Fatal(err)
	}
	if st, err := parseAccountSettings(j); err != nil || st.Quality != 3 || !st.YouTubeLikes {
		t.Fatalf("got %+v, %v; want High (3) and YouTube likes on", st, err)
	}
	if _, err := parseAccountSettings(map[string]any{}); err == nil {
		t.Fatal("no setting should be an error")
	}
}

func mustJSON(t *testing.T, s string) obj {
	t.Helper()
	var j obj
	if err := json.Unmarshal([]byte(s), &j); err != nil {
		t.Fatal(err)
	}
	return j
}

func TestParseChannels(t *testing.T) {
	var j map[string]any
	// The shape of account/accounts_list: accountItems inside sections.
	if err := json.Unmarshal([]byte(`{"actions":[{"getMultiPageMenuAction":{"menu":{"multiPageMenuRenderer":{"sections":[
	 {"accountSectionListRenderer":{"contents":[{"accountItemSectionRenderer":{"contents":[
	  {"accountItem":{"accountName":{"simpleText":"Ann"},"channelHandle":{"runs":[{"text":"@ann"}]},
	   "accountPhoto":{"thumbnails":[{"url":"https://p/a=s48-c"}]},"isSelected":true,
	   "serviceEndpoint":{"selectActiveIdentityEndpoint":{"supportedTokens":[{"offlineCacheKeyToken":{"clientCacheKey":"x"}},{"accountSigninToken":{"signinUrl":"/signin?authuser=0&pageid=1&next=a"}}]}}}},
	  {"accountItem":{"accountName":{"simpleText":"Ann Music"},
	   "serviceEndpoint":{"selectActiveIdentityEndpoint":{"supportedTokens":[{"accountSigninToken":{"signinUrl":"https://music.youtube.com/signin?authuser=0&pageid=2"}}]}}}},
	  {"accountItem":{"accountName":{"simpleText":"No way to switch"}}}
	 ]}}]}}]}}}}]}`), &j); err != nil {
		t.Fatal(err)
	}
	got := parseChannels(j)
	if len(got) != 2 {
		t.Fatalf("got %d channels, want 2: %+v", len(got), got)
	}
	if !got[0].Selected || got[0].Name != "Ann" || got[0].Handle != "@ann" || got[0].SwitchURL != "https://music.youtube.com/signin?authuser=0&pageid=1&next=a" {
		t.Errorf("first channel = %+v", got[0])
	}
	if got[1].Selected || got[1].SwitchURL != "https://music.youtube.com/signin?authuser=0&pageid=2" {
		t.Errorf("second channel = %+v", got[1])
	}
}

// An album's header links its artist.
func TestParseHeaderArtist(t *testing.T) {
	var j obj
	if err := json.Unmarshal([]byte(`{"header":{"musicResponsiveHeaderRenderer":{
		"title":{"runs":[{"text":"Afterglow"}]},
		"straplineTextOne":{"runs":[{"text":"The Night Gophers","navigationEndpoint":{"browseEndpoint":{"browseId":"UCgophers"}}}]}
	}}}`), &j); err != nil {
		t.Fatal(err)
	}
	h := parseHeader(j)
	if h == nil || h.Strapline != "The Night Gophers" || h.StraplineID != "UCgophers" {
		t.Fatalf("header %+v", h)
	}
}
