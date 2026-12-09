package ytm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gophony/internal/i18n"
	"regexp"
	"strings"

	"github.com/egoist/mygo"
)

// The YouTube Music data the native UI shows. Requests go through the
// hidden player page, which holds the user's session, so they are made
// exactly as YouTube Music's own web app makes them.

// Item is a song, video, album, playlist or artist.
type Item struct {
	Title    string
	Subtitle string
	Thumb    string
	Duration string
	VideoID  string
	// Round marks artists, whose pictures are circles.
	Round bool
	// Wide marks videos, whose pictures are 16:9.
	Wide bool
	// PageType is what Browse opens: MUSIC_PAGE_TYPE_ALBUM, _PLAYLIST,
	// _ARTIST…
	PageType string
	// Browse is the browseEndpoint that opens the item, if any.
	BrowseID     string
	BrowseParams string
	// Play is the endpoint that plays it (watchEndpoint or
	// watchPlaylistEndpoint), as JSON.
	Play string
	// Columns are the extra columns of a list row: artist, album.
	Columns []string
	// SetVideoID is the song's entry in the playlist it is listed in,
	// which removing it from there names.
	SetVideoID string
	// AlbumID and ArtistID are the pages of the song's album and artist.
	AlbumID, ArtistID string
	// Author is who made a playlist: an artist, a user, YouTube Music.
	Author string
	// LibAdd and LibRemove are the feedback tokens that save the song to
	// the library or take it out; InLibrary is whether it is there.
	LibAdd, LibRemove string
	InLibrary         bool
}

// Opens reports whether a click opens a page rather than playing.
func (it Item) Opens() bool { return it.BrowseID != "" && it.VideoID == "" }

// SectionKind is how a section lays out its items.
type SectionKind int

const (
	SectionCards SectionKind = iota // a row of cards that scrolls sideways
	SectionList                     // rows of songs
	SectionGrid                     // cards that wrap
	SectionTop                      // a search's top result
)

// Section is a shelf of a page.
type Section struct {
	Title    string
	Kicker   string // the small line above the title
	Kind     SectionKind
	Items    []Item
	MoreID   string // a browseId showing all of the shelf
	Carousel bool   // songs from a carousel, which scroll sideways
	MoreArgs string
}

// Header is the top of an album, playlist or artist page.
type Header struct {
	Title     string
	Strapline string // the album's artist
	// StraplineID is the page of the album's artist, if it links to one.
	StraplineID string
	Subtitle    string // "Album • 1987"
	Second      string // "10 songs • 36 minutes"
	Description string
	Thumb       string
	Banner      bool // an artist's wide picture
	Play        string
	Shuffle     string
	// PlaylistID is the album's or playlist's playlist, which saving to
	// the library, or adding a song to it, names.
	PlaylistID string
	// Editable marks a playlist of the user's own: songs can be removed.
	Editable bool
	// CanSave marks a page the user can save to the library (signed in,
	// not their own), and Saved whether it is.
	CanSave, Saved bool
	// ChannelID is an artist's, to follow; Followed whether the user does.
	ChannelID string
	Followed  bool
}

// Page is a browsed or searched page.
type Page struct {
	Header       *Header
	Sections     []Section
	Continuation string
}

// API calls YouTube Music's internal API through the player page.
type API struct {
	page func() *mygo.Page
}

// New is the API of the player page that page returns, once it is there.
func New(page func() *mygo.Page) *API { return &API{page: page} }

// Page is the player page, or nil before it is there.
func (a *API) Page() *mygo.Page {
	if a == nil || a.page == nil {
		return nil
	}
	return a.page()
}

func (a *API) call(ctx context.Context, endpoint string, body map[string]any) (map[string]any, error) {
	return a.callIn(ctx, endpoint, body, i18n.Current())
}

// callIn calls endpoint with the answer in the language hl.
func (a *API) callIn(ctx context.Context, endpoint string, body map[string]any, hl string) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a == nil || a.page == nil {
		return nil, errors.New("the player is not ready")
	}
	p := a.page()
	if p == nil {
		return nil, errors.New("the player is not ready")
	}
	b, _ := json.Marshal(body)
	js := fmt.Sprintf("return await window.__gophony.api(%q, %s, %q)", endpoint, b, hl)
	text, err := mygo.EvalAs[string](p, "if (!window.__gophony) throw new Error('loading'); "+js)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return nil, err
	}
	if e, ok := out["error"].(map[string]any); ok {
		return nil, fmt.Errorf("%v", e["message"])
	}
	return out, nil
}

// Browse fetches the page of a browseId: FEmusic_home, an album, a
// playlist (VL…), an artist (UC…).
func (a *API) Browse(ctx context.Context, id, params string) (*Page, error) {
	body := map[string]any{"browseId": id}
	if params != "" {
		body["params"] = params
	}
	j, err := a.call(ctx, "browse", body)
	if err != nil {
		return nil, err
	}
	return ParsePage(j), nil
}

// More fetches the next part of a page.
func (a *API) More(ctx context.Context, token string) (*Page, error) {
	j, err := a.call(ctx, "browse", map[string]any{"continuation": token})
	if err != nil {
		return nil, err
	}
	return ParsePage(j), nil
}

// Search searches YouTube Music.
func (a *API) Search(ctx context.Context, q string) (*Page, error) {
	j, err := a.call(ctx, "search", map[string]any{"query": q})
	if err != nil {
		return nil, err
	}
	return ParsePage(j), nil
}

// Account is who the player page is signed in as.
type Account struct {
	LoggedIn bool   `json:"loggedIn"`
	Name     string `json:"name"`
	Handle   string `json:"handle"` // @handle, or the email
	Photo    string `json:"photo"`
}

// Account reports whether the player page is signed in, and as whom.
func (a *API) Account() Account {
	if a == nil || a.page == nil {
		return Account{}
	}
	p := a.page()
	if p == nil {
		return Account{}
	}
	v, err := mygo.EvalAs[Account](p, "return window.__gophony ? await window.__gophony.account() : {loggedIn: false}")
	if err != nil {
		return Account{}
	}
	return v
}

// Channel is one of the channels of the Google account that is signed in:
// the account itself, and each brand account it manages.
type Channel struct {
	Name, Handle, Photo string
	Selected            bool
	// SwitchURL is the address that makes the channel the active one.
	SwitchURL string
}

// Channels lists the channels the signed-in account can switch between, as
// YouTube Music's own account menu does.
func (a *API) Channels(ctx context.Context) ([]Channel, error) {
	j, err := a.call(ctx, "account/accounts_list", map[string]any{})
	if err != nil {
		return nil, err
	}
	return parseChannels(j), nil
}

// parseChannels finds the accountItems of account/accounts_list's answer.
func parseChannels(j map[string]any) []Channel {
	var out []Channel
	var walk func(o any)
	walk = func(o any) {
		switch o := o.(type) {
		case obj:
			if it, ok := o["accountItem"].(obj); ok {
				ch := Channel{
					Name:     runs(it["accountName"]),
					Handle:   runs(it["channelHandle"]),
					Photo:    thumb(it["accountPhoto"], 96),
					Selected: it["isSelected"] == true,
				}
				for _, t := range list(it, "serviceEndpoint", "selectActiveIdentityEndpoint", "supportedTokens") {
					if u := str(t, "accountSigninToken", "signinUrl"); u != "" {
						ch.SwitchURL = u
					}
				}
				if strings.HasPrefix(ch.SwitchURL, "/") {
					ch.SwitchURL = "https://music.youtube.com" + ch.SwitchURL
				}
				if ch.Name != "" && ch.SwitchURL != "" {
					out = append(out, ch)
				}
				return
			}
			for _, v := range o {
				walk(v)
			}
		case []any:
			for _, v := range o {
				walk(v)
			}
		}
	}
	walk(j)
	return out
}

// AccountSettings are the settings of the account, on YouTube Music's web
// player (its Settings), that Gophony shows in its own.
type AccountSettings struct {
	// Quality is the audio quality: 1 Low, 2 Normal, 3 High. The player
	// streams at it from the next track on.
	Quality int
	// YouTubeLikes shows the music liked in YouTube's other apps in Liked
	// Songs too. Off, only what was liked in YouTube Music shows there.
	YouTubeLikes bool
}

// The settings' ids, for account/set_setting.
const (
	audioQualitySetting = "304"
	youtubeLikesSetting = "371"
)

// AccountSettings reads the account's settings.
func (a *API) AccountSettings(ctx context.Context) (AccountSettings, error) {
	j, err := a.call(ctx, "account/get_setting", map[string]any{})
	if err != nil {
		return AccountSettings{}, err
	}
	return parseAccountSettings(j)
}

// parseAccountSettings finds the settings in account/get_setting's answer.
func parseAccountSettings(j map[string]any) (AccountSettings, error) {
	var st AccountSettings
	var walk func(o any)
	walk = func(o any) {
		switch o := o.(type) {
		case map[string]any:
			if r, ok := o["settingMenuItemRenderer"].(map[string]any); ok {
				if id, _ := get(r, "updateServiceEndpoint", "setSettingEndpoint", "settingItemId").(string); id == audioQualitySetting {
					if sel, _ := r["selected"].(bool); sel {
						if v, _ := r["value"].(string); v != "" {
							fmt.Sscan(v, &st.Quality)
						}
					}
				}
			}
			if r, ok := o["settingBooleanRenderer"].(map[string]any); ok {
				if id, _ := r["itemId"].(string); id == "MUSIC_SHOW_YT_LIKES" {
					st.YouTubeLikes, _ = r["enabled"].(bool)
				}
			}
			for _, v := range o {
				walk(v)
			}
		case []any:
			for _, v := range o {
				walk(v)
			}
		}
	}
	walk(j)
	if st.Quality < 1 || st.Quality > 3 {
		return st, errors.New("no audio quality setting")
	}
	return st, nil
}

// SetAudioQuality sets the account's audio quality, 1 to 3.
func (a *API) SetAudioQuality(ctx context.Context, q int) error {
	_, err := a.call(ctx, "account/set_setting", map[string]any{
		"settingItemId": audioQualitySetting,
		"newValue":      map[string]any{"intValue": fmt.Sprint(q)},
	})
	return err
}

// SetYouTubeLikes sets whether Liked Songs has YouTube's likes too.
func (a *API) SetYouTubeLikes(ctx context.Context, on bool) error {
	_, err := a.call(ctx, "account/set_setting", map[string]any{
		"settingItemId": youtubeLikesSetting,
		"newValue":      map[string]any{"boolValue": on},
	})
	return err
}

// ---- the library -------------------------------------------------------

// PlaylistOption is one of the user's playlists, as "Save to playlist"
// lists them.
type PlaylistOption struct {
	Title, ID string
	// Has marks a playlist that already holds the song.
	Has bool
}

// BareID is a playlist's ID without the VL its page's browseId has.
func BareID(id string) string { return strings.TrimPrefix(id, "VL") }

// MyPlaylists lists the playlists a song can be added to: the user's own,
// most recent first, each marked if it holds videoID already.
func (a *API) MyPlaylists(ctx context.Context, videoID string) ([]PlaylistOption, error) {
	j, err := a.call(ctx, "playlist/get_add_to_playlist", map[string]any{"videoIds": []string{videoID}})
	if err != nil {
		return nil, err
	}
	return parseMyPlaylists(j), nil
}

func parseMyPlaylists(j obj) []PlaylistOption {
	var out []PlaylistOption
	var walk func(o any)
	walk = func(o any) {
		switch o := o.(type) {
		case obj:
			if r := get(o, "playlistAddToOptionRenderer"); r != nil {
				if id := str(r, "playlistId"); id != "" {
					out = append(out, PlaylistOption{Title: runs(get(r, "title")), ID: id, Has: str(r, "containsSelectedVideos") == "ALL"})
				}
				return
			}
			for _, v := range o {
				walk(v)
			}
		case []any:
			for _, v := range o {
				walk(v)
			}
		}
	}
	walk(j)
	return out
}

// editPlaylist applies actions to a playlist of the user's.
func (a *API) editPlaylist(ctx context.Context, playlistID string, actions ...obj) error {
	j, err := a.call(ctx, "browse/edit_playlist", map[string]any{"playlistId": BareID(playlistID), "actions": actions})
	if err != nil {
		return err
	}
	if st := str(j, "status"); st != "" && st != "STATUS_SUCCEEDED" {
		return fmt.Errorf("edit_playlist: %s", st)
	}
	return nil
}

// AddToPlaylist adds a song to a playlist of the user's, unless it holds
// it already.
func (a *API) AddToPlaylist(ctx context.Context, playlistID, videoID string) error {
	return a.editPlaylist(ctx, playlistID, obj{"action": "ACTION_ADD_VIDEO", "addedVideoId": videoID, "dedupeOption": "DEDUPE_OPTION_SKIP"})
}

// RemoveFromPlaylist removes a song's entry (setVideoID) from a playlist
// of the user's.
func (a *API) RemoveFromPlaylist(ctx context.Context, playlistID, videoID, setVideoID string) error {
	return a.editPlaylist(ctx, playlistID, obj{"action": "ACTION_REMOVE_VIDEO", "removedVideoId": videoID, "setVideoId": setVideoID})
}

// MoveInPlaylist moves a song's entry (setVideoID) of a playlist of the
// user's to before the entry successor, or to the end for "".
func (a *API) MoveInPlaylist(ctx context.Context, playlistID, setVideoID, successor string) error {
	act := obj{"action": "ACTION_MOVE_VIDEO_BEFORE", "setVideoId": setVideoID}
	if successor != "" {
		act["movedSetVideoIdSuccessor"] = successor
	}
	return a.editPlaylist(ctx, playlistID, act)
}

// SetInLibrary saves a song to the library or takes it out, with the
// feedback token its menu gave for that.
func (a *API) SetInLibrary(ctx context.Context, token string) error {
	j, err := a.call(ctx, "feedback", map[string]any{"feedbackTokens": []string{token}})
	if err != nil {
		return err
	}
	if res := list(j, "feedbackResponses"); len(res) > 0 {
		if ok, _ := get(res, 0, "isProcessed").(bool); !ok {
			return errors.New("feedback: not processed")
		}
	}
	return nil
}

// Follow follows an artist's channel, or stops.
func (a *API) Follow(ctx context.Context, channelID string, on bool) error {
	ep := "subscription/unsubscribe"
	if on {
		ep = "subscription/subscribe"
	}
	_, err := a.call(ctx, ep, map[string]any{"channelIds": []string{channelID}, "params": "EgIIGxgA"})
	return err
}

// CreatePlaylist makes a private playlist holding videoIDs, and returns it.
func (a *API) CreatePlaylist(ctx context.Context, title string, videoIDs ...string) (string, error) {
	body := map[string]any{"title": title, "privacyStatus": "PRIVATE"}
	if len(videoIDs) > 0 {
		body["videoIds"] = videoIDs
	}
	j, err := a.call(ctx, "playlist/create", body)
	if err != nil {
		return "", err
	}
	id := str(j, "playlistId")
	if id == "" {
		return "", errors.New("playlist/create: no playlist")
	}
	return id, nil
}

// SavePlaylist saves an album or a playlist to the library, or removes it.
func (a *API) SavePlaylist(ctx context.Context, playlistID string, save bool) error {
	ep := "like/removelike"
	if save {
		ep = "like/like"
	}
	_, err := a.call(ctx, ep, map[string]any{"target": map[string]any{"playlistId": BareID(playlistID)}})
	return err
}

// ---- parsing ------------------------------------------------------------

type obj = map[string]any

func get(o any, path ...any) any {
	for _, k := range path {
		switch k := k.(type) {
		case string:
			m, ok := o.(obj)
			if !ok {
				return nil
			}
			o = m[k]
		case int:
			l, ok := o.([]any)
			if !ok || k >= len(l) {
				return nil
			}
			o = l[k]
		}
	}
	return o
}

func str(o any, path ...any) string {
	s, _ := get(o, path...).(string)
	return s
}

func list(o any, path ...any) []any {
	l, _ := get(o, path...).([]any)
	return l
}

// runs joins the text of a text object's runs.
func runs(o any) string {
	if s := str(o, "simpleText"); s != "" {
		return s
	}
	var b strings.Builder
	for _, r := range list(o, "runs") {
		b.WriteString(str(r, "text"))
	}
	return b.String()
}

// find returns the first value under key, searching depth first.
func find(o any, key string) any {
	switch o := o.(type) {
	case obj:
		if v, ok := o[key]; ok {
			return v
		}
		for _, v := range o {
			if r := find(v, key); r != nil {
				return r
			}
		}
	case []any:
		for _, v := range o {
			if r := find(v, key); r != nil {
				return r
			}
		}
	}
	return nil
}

var sizeRe = regexp.MustCompile(`=w\d+-h\d+`)

// thumb picks the largest thumbnail under o and asks for it at about px.
func thumb(o any, px int) string {
	ts := list(find(o, "thumbnails"))
	if len(ts) == 0 {
		return ""
	}
	u := str(ts[len(ts)-1], "url")
	if sizeRe.MatchString(u) {
		u = sizeRe.ReplaceAllString(u, fmt.Sprintf("=w%d-h%d", px, px))
	}
	if strings.HasPrefix(u, "//") {
		u = "https:" + u
	}
	return u
}

func endpointJSON(o any) string {
	if o == nil {
		return ""
	}
	m, ok := o.(obj)
	if !ok {
		return ""
	}
	clean := obj{}
	for _, k := range []string{"watchEndpoint", "watchPlaylistEndpoint"} {
		if v, ok := m[k]; ok {
			clean[k] = v
		}
	}
	if len(clean) == 0 {
		return ""
	}
	b, _ := json.Marshal(clean)
	return string(b)
}

func ParsePage(j obj) *Page {
	p := &Page{}
	p.Header = parseHeader(j)
	var walk func(o any)
	walk = func(o any) {
		switch o := o.(type) {
		case obj:
			for k, v := range o {
				if s, ok := parseShelf(k, v); ok {
					if len(s.Items) > 0 {
						p.Sections = append(p.Sections, s)
					}
					continue
				}
				if k == "nextContinuationData" && p.Continuation == "" {
					p.Continuation = str(v, "continuation")
				}
				if k == "continuationItemRenderer" && p.Continuation == "" {
					p.Continuation = str(v, "continuationEndpoint", "continuationCommand", "token")
				}
				walk(v)
			}
		case []any:
			for _, v := range o {
				walk(v)
			}
		}
	}
	// Walk the contents first, in order, so that shelves keep theirs.
	for _, k := range []string{"contents", "continuationContents", "onResponseReceivedActions"} {
		walk(j[k])
	}
	return mergeSections(p)
}

// mergeSections joins runs of untitled song lists, as signed-out search
// results come one song per section.
func mergeSections(p *Page) *Page {
	var out []Section
	for _, s := range p.Sections {
		if n := len(out); n > 0 && s.Kind == SectionList && out[n-1].Kind == SectionList && (s.Title == "" || s.Title == out[n-1].Title) {
			out[n-1].Items = append(out[n-1].Items, s.Items...)
			continue
		}
		out = append(out, s)
	}
	p.Sections = out
	return p
}

func parseShelf(k string, v any) (Section, bool) {
	var s Section
	switch k {
	case "musicCarouselShelfRenderer":
		h := get(v, "header", "musicCarouselShelfBasicHeaderRenderer")
		s.Title = runs(get(h, "title"))
		s.Kicker = runs(get(h, "strapline"))
		s.MoreID = str(h, "moreContentButton", "buttonRenderer", "navigationEndpoint", "browseEndpoint", "browseId")
		s.Kind = SectionCards
		for _, c := range list(v, "contents") {
			if it, ok := parseItem(c); ok {
				s.Items = append(s.Items, it)
			}
		}
		if len(s.Items) > 0 && s.Items[0].Columns != nil {
			s.Kind = SectionList // a carousel of song rows
			s.Carousel = true
		}
	case "musicShelfRenderer", "musicPlaylistShelfRenderer", "itemSectionRenderer":
		s.Title = runs(get(v, "title"))
		s.Kind = SectionList
		for _, c := range list(v, "contents") {
			if it, ok := parseItem(c); ok {
				s.Items = append(s.Items, it)
			}
		}
		s.MoreID = str(v, "bottomEndpoint", "browseEndpoint", "browseId")
	case "gridRenderer":
		s.Title = runs(get(v, "header", "gridHeaderRenderer", "title"))
		s.Kind = SectionGrid
		for _, c := range list(v, "items") {
			if it, ok := parseItem(c); ok {
				s.Items = append(s.Items, it)
			}
		}
	case "musicCardShelfRenderer":
		s.Kind = SectionTop
		s.Title = "Top result"
		top := Item{
			Title:    runs(get(v, "title")),
			Subtitle: runs(get(v, "subtitle")),
			Thumb:    thumb(get(v, "thumbnail"), 240),
			Round:    strings.Contains(str(v, "thumbnail", "musicThumbnailRenderer", "thumbnailCrop"), "CIRCLE"),
		}
		nav := get(v, "title", "runs", 0, "navigationEndpoint")
		top.BrowseID = str(nav, "browseEndpoint", "browseId")
		top.PageType = str(nav, "browseEndpoint", "browseEndpointContextSupportedConfigs", "browseEndpointContextMusicConfig", "pageType")
		top.VideoID = str(nav, "watchEndpoint", "videoId")
		top.Play = endpointJSON(nav)
		if top.Play == "" {
			top.Play = endpointJSON(find(get(v, "thumbnailOverlay"), "playNavigationEndpoint"))
		}
		s.Items = append(s.Items, top)
		for _, c := range list(v, "contents") {
			if it, ok := parseItem(c); ok {
				s.Items = append(s.Items, it)
			}
		}
	default:
		return s, false
	}
	return s, true
}

func parseItem(c any) (Item, bool) {
	if r := get(c, "musicTwoRowItemRenderer"); r != nil {
		it := Item{
			Title:    runs(get(r, "title")),
			Subtitle: runs(get(r, "subtitle")),
			Thumb:    thumb(get(r, "thumbnailRenderer"), 544),
		}
		nav := get(r, "navigationEndpoint")
		it.BrowseID = str(nav, "browseEndpoint", "browseId")
		it.BrowseParams = str(nav, "browseEndpoint", "params")
		it.PageType = str(nav, "browseEndpoint", "browseEndpointContextSupportedConfigs", "browseEndpointContextMusicConfig", "pageType")
		it.VideoID = str(nav, "watchEndpoint", "videoId")
		it.Play = endpointJSON(nav)
		if it.Play == "" {
			it.Play = endpointJSON(find(get(r, "thumbnailOverlay"), "playNavigationEndpoint"))
		}
		it.Round = it.PageType == "MUSIC_PAGE_TYPE_ARTIST" || strings.Contains(str(r, "thumbnailRenderer", "musicThumbnailRenderer", "thumbnailCrop"), "CIRCLE")
		it.Wide = strings.Contains(str(r, "aspectRatio"), "16_9")
		for _, run := range list(r, "subtitle", "runs") {
			switch str(run, "navigationEndpoint", "browseEndpoint", "browseEndpointContextSupportedConfigs", "browseEndpointContextMusicConfig", "pageType") {
			case "MUSIC_PAGE_TYPE_ARTIST", "MUSIC_PAGE_TYPE_USER_CHANNEL":
				if it.Author == "" {
					it.Author = str(run, "text")
				}
			}
		}
		return it, it.Title != ""
	}
	if r := get(c, "musicResponsiveListItemRenderer"); r != nil {
		cols := list(r, "flexColumns")
		col := func(i int) any { return get(cols, i, "musicResponsiveListItemFlexColumnRenderer", "text") }
		it := Item{Title: runs(col(0)), Thumb: thumb(get(r, "thumbnail"), 120)}
		for i := 1; i < len(cols); i++ {
			if t := runs(col(i)); t != "" {
				it.Columns = append(it.Columns, t)
			}
		}
		if it.Columns == nil {
			it.Columns = []string{}
		}
		it.Subtitle = strings.Join(it.Columns, " • ")
		it.Duration = runs(get(r, "fixedColumns", 0, "musicResponsiveListItemFixedColumnRenderer", "text"))
		it.VideoID = str(r, "playlistItemData", "videoId")
		titleNav := get(col(0), "runs", 0, "navigationEndpoint")
		if it.VideoID == "" {
			it.VideoID = str(titleNav, "watchEndpoint", "videoId")
		}
		it.Play = endpointJSON(titleNav)
		if it.Play == "" {
			it.Play = endpointJSON(find(get(r, "overlay"), "playNavigationEndpoint"))
		}
		if it.Play == "" && it.VideoID != "" {
			b, _ := json.Marshal(obj{"watchEndpoint": obj{"videoId": it.VideoID}})
			it.Play = string(b)
		}
		nav := get(r, "navigationEndpoint")
		it.BrowseID = str(nav, "browseEndpoint", "browseId")
		it.BrowseParams = str(nav, "browseEndpoint", "params")
		it.PageType = str(nav, "browseEndpoint", "browseEndpointContextSupportedConfigs", "browseEndpointContextMusicConfig", "pageType")
		it.Round = it.PageType == "MUSIC_PAGE_TYPE_ARTIST"
		it.SetVideoID = str(r, "playlistItemData", "playlistSetVideoId")
		// The album and the artist: from the row's menu (Go to album, Go
		// to artist), else from the links in its columns.
		var browses []any
		for _, m := range list(r, "menu", "menuRenderer", "items") {
			browses = append(browses, get(m, "menuNavigationItemRenderer", "navigationEndpoint", "browseEndpoint"))
			// Signed in: "Save to library" or "Remove from library", a
			// toggle whose two feedback tokens add and remove the song.
			if t := get(m, "toggleMenuServiceItemRenderer"); t != nil {
				on, off := str(t, "defaultServiceEndpoint", "feedbackEndpoint", "feedbackToken"), str(t, "toggledServiceEndpoint", "feedbackEndpoint", "feedbackToken")
				if on == "" || off == "" {
					continue
				}
				switch str(t, "defaultIcon", "iconType") {
				case "LIBRARY_ADD", "BOOKMARK_BORDER":
					it.LibAdd, it.LibRemove = on, off
				case "LIBRARY_SAVED", "LIBRARY_REMOVE", "BOOKMARK":
					it.LibAdd, it.LibRemove, it.InLibrary = off, on, true
				}
			}
		}
		for i := 1; i < len(cols); i++ {
			for _, run := range list(col(i), "runs") {
				browses = append(browses, get(run, "navigationEndpoint", "browseEndpoint"))
			}
		}
		for _, b := range browses {
			id := str(b, "browseId")
			switch str(b, "browseEndpointContextSupportedConfigs", "browseEndpointContextMusicConfig", "pageType") {
			case "MUSIC_PAGE_TYPE_ALBUM":
				if it.AlbumID == "" {
					it.AlbumID = id
				}
			case "MUSIC_PAGE_TYPE_ARTIST", "MUSIC_PAGE_TYPE_USER_CHANNEL":
				if it.ArtistID == "" {
					it.ArtistID = id
				}
			}
		}
		return it, it.Title != ""
	}
	return Item{}, false
}

func parseHeader(j obj) *Header {
	if r := find(j, "musicResponsiveHeaderRenderer"); r != nil {
		h := &Header{
			Title:       runs(get(r, "title")),
			Strapline:   runs(get(r, "straplineTextOne")),
			Subtitle:    runs(get(r, "subtitle")),
			Second:      runs(get(r, "secondSubtitle")),
			Description: runs(get(r, "description", "musicDescriptionShelfRenderer", "description")),
			Thumb:       thumb(get(r, "thumbnail"), 544),
		}
		for _, run := range list(r, "straplineTextOne", "runs") {
			if id := str(run, "navigationEndpoint", "browseEndpoint", "browseId"); id != "" {
				h.StraplineID = id
				break
			}
		}
		h.Play = endpointJSON(find(get(r, "buttons"), "playNavigationEndpoint"))
		parseLibraryState(j, r, h)
		return h
	}
	for _, k := range []string{"musicImmersiveHeaderRenderer", "musicVisualHeaderRenderer"} {
		if r := find(j, k); r != nil {
			h := &Header{
				Title:       runs(get(r, "title")),
				Description: runs(get(r, "description")),
				Thumb:       thumb(get(r, "thumbnail"), 1200),
				Banner:      true,
			}
			h.Play = endpointJSON(get(r, "startRadioButton", "buttonRenderer", "navigationEndpoint"))
			h.Shuffle = endpointJSON(get(r, "playButton", "buttonRenderer", "navigationEndpoint"))
			if sb := get(r, "subscriptionButton", "subscribeButtonRenderer"); sb != nil {
				h.ChannelID = str(sb, "channelId")
				h.Followed, _ = get(sb, "subscribed").(bool)
			}
			return h
		}
	}
	if r := find(j, "musicDetailHeaderRenderer"); r != nil {
		h := &Header{
			Title:       runs(get(r, "title")),
			Subtitle:    runs(get(r, "subtitle")),
			Second:      runs(get(r, "secondSubtitle")),
			Description: runs(get(r, "description")),
			Thumb:       thumb(get(r, "thumbnail"), 544),
		}
		parseLibraryState(j, r, h)
		return h
	}
	return nil
}

// parseLibraryState reads, from an album's or playlist's header r, its
// playlist, whether it is the user's own, and whether it is saved.
func parseLibraryState(j obj, r any, h *Header) {
	h.Editable = find(j, "musicEditablePlaylistDetailHeaderRenderer") != nil
	// Signed in, the bookmark button likes the playlist; signed out, it
	// opens a prompt to sign in, and there is nothing to save.
	if t := find(get(r, "buttons"), "toggleButtonRenderer"); t != nil {
		if like := find(t, "likeEndpoint"); like != nil {
			h.CanSave = !h.Editable
			h.Saved, _ = get(t, "isToggled").(bool)
			h.PlaylistID = str(like, "target", "playlistId")
		}
	}
	if h.PlaylistID == "" {
		play := find(get(r, "buttons"), "playNavigationEndpoint")
		if h.PlaylistID = str(play, "watchPlaylistEndpoint", "playlistId"); h.PlaylistID == "" {
			h.PlaylistID = str(play, "watchEndpoint", "playlistId")
		}
	}
	if h.PlaylistID == "" && h.Editable {
		h.PlaylistID = str(find(j, "musicEditablePlaylistDetailHeaderRenderer"), "playlistId")
	}
}
