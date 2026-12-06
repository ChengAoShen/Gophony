package ytm

import (
	"slices"
	"testing"
)

// A song row knows its entry in the playlist, its album and its artist.
func TestParseSongRowLinks(t *testing.T) {
	row := mustJSON(t, `{"musicResponsiveListItemRenderer":{
		"flexColumns":[
			{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"Song","navigationEndpoint":{"watchEndpoint":{"videoId":"v1"}}}]}}},
			{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"Artist","navigationEndpoint":{"browseEndpoint":{"browseId":"UCart","browseEndpointContextSupportedConfigs":{"browseEndpointContextMusicConfig":{"pageType":"MUSIC_PAGE_TYPE_ARTIST"}}}}}]}}}
		],
		"playlistItemData":{"videoId":"v1","playlistSetVideoId":"SET1"},
		"menu":{"menuRenderer":{"items":[
			{"menuNavigationItemRenderer":{"text":{"runs":[{"text":"Go to album"}]},"navigationEndpoint":{"browseEndpoint":{"browseId":"MPREalb","browseEndpointContextSupportedConfigs":{"browseEndpointContextMusicConfig":{"pageType":"MUSIC_PAGE_TYPE_ALBUM"}}}}}}
		]}}}}`)
	it, ok := parseItem(row)
	if !ok {
		t.Fatal("row not parsed")
	}
	if it.SetVideoID != "SET1" || it.AlbumID != "MPREalb" || it.ArtistID != "UCart" {
		t.Fatalf("got set=%q album=%q artist=%q", it.SetVideoID, it.AlbumID, it.ArtistID)
	}
}

// A playlist of the user's is editable and not savable; someone else's,
// signed in, can be saved, and says whether it is.
func TestParseLibraryState(t *testing.T) {
	mine := parseHeader(mustJSON(t, `{"header":{"musicEditablePlaylistDetailHeaderRenderer":{"playlistId":"PLmine","header":{"musicResponsiveHeaderRenderer":{
		"title":{"runs":[{"text":"Mine"}]},"buttons":[]}}}}}`))
	if !mine.Editable || mine.CanSave || mine.PlaylistID != "PLmine" {
		t.Fatalf("own playlist: %+v", mine)
	}
	saved := parseHeader(mustJSON(t, `{"header":{"musicResponsiveHeaderRenderer":{"title":{"runs":[{"text":"Album"}]},"buttons":[
		{"toggleButtonRenderer":{"isToggled":true,"defaultServiceEndpoint":{"likeEndpoint":{"status":"LIKE","target":{"playlistId":"OLAK5uy_x"}}}}}]}}}`))
	if saved.Editable || !saved.CanSave || !saved.Saved || saved.PlaylistID != "OLAK5uy_x" {
		t.Fatalf("saved album: %+v", saved)
	}
	signedOut := parseHeader(mustJSON(t, `{"header":{"musicResponsiveHeaderRenderer":{"title":{"runs":[{"text":"Album"}]},"buttons":[
		{"toggleButtonRenderer":{"defaultNavigationEndpoint":{"modalEndpoint":{}}}},
		{"musicPlayButtonRenderer":{"playNavigationEndpoint":{"watchPlaylistEndpoint":{"playlistId":"OLAK5uy_y"}}}}]}}}`))
	if signedOut.CanSave || signedOut.PlaylistID != "OLAK5uy_y" {
		t.Fatalf("signed out: %+v", signedOut)
	}
}

func TestParseMyPlaylists(t *testing.T) {
	got := parseMyPlaylists(mustJSON(t, `{"contents":[{"addToPlaylistRenderer":{"playlists":[
		{"playlistAddToOptionRenderer":{"playlistId":"PL1","title":{"runs":[{"text":"Chill"}]},"containsSelectedVideos":"NONE"}},
		{"playlistAddToOptionRenderer":{"playlistId":"PL2","title":{"runs":[{"text":"Road"}]},"containsSelectedVideos":"ALL"}}]}}]}`))
	want := []PlaylistOption{{"Chill", "PL1", false}, {"Road", "PL2", true}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// An artist's page says whom to follow and whether the user does.
func TestParseFollow(t *testing.T) {
	h := parseHeader(mustJSON(t, `{"header":{"musicImmersiveHeaderRenderer":{"title":{"runs":[{"text":"Artist"}]},
		"subscriptionButton":{"subscribeButtonRenderer":{"channelId":"UCx","subscribed":true}}}}}`))
	if h.ChannelID != "UCx" || !h.Followed {
		t.Fatalf("%+v", h)
	}
}

// A song's menu, signed in, carries the tokens that save it to the
// library and take it out, the right way round for where it is.
func TestParseLibraryTokens(t *testing.T) {
	row := func(icon string) string {
		return `{"musicResponsiveListItemRenderer":{"flexColumns":[{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"Song"}]}}}],
		"playlistItemData":{"videoId":"v"},"menu":{"menuRenderer":{"items":[{"toggleMenuServiceItemRenderer":{"defaultIcon":{"iconType":"` + icon + `"},
		"defaultServiceEndpoint":{"feedbackEndpoint":{"feedbackToken":"T1"}},"toggledServiceEndpoint":{"feedbackEndpoint":{"feedbackToken":"T2"}}}}]}}}}`
	}
	out, _ := parseItem(mustJSON(t, row("LIBRARY_ADD")))
	if out.InLibrary || out.LibAdd != "T1" || out.LibRemove != "T2" {
		t.Fatalf("not in library: %+v", out)
	}
	in, _ := parseItem(mustJSON(t, row("LIBRARY_SAVED")))
	if !in.InLibrary || in.LibAdd != "T2" || in.LibRemove != "T1" {
		t.Fatalf("in library: %+v", in)
	}
}
