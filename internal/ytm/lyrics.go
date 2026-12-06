package ytm

import (
	"context"
	"errors"
	"strings"
)

// ErrNoLyrics is YouTube Music having no lyrics for a song.
var ErrNoLyrics = errors.New("no lyrics")

// Lyrics are videoID's lyrics on YouTube Music, plain, and where they are
// from (as "LyricFind"): the lyrics tab, a browse page (MPLY…) named in
// the "next" response, holds them in its description shelf.
func (api *API) Lyrics(ctx context.Context, videoID string) (text, source string, err error) {
	if api == nil || videoID == "" {
		return "", "", ErrNoLyrics
	}
	next, err := api.call(ctx, "next", map[string]any{"videoId": videoID})
	if err != nil {
		return "", "", err
	}
	id := ""
	walk(next, func(o obj) bool {
		if b, ok := o["browseEndpoint"].(obj); ok {
			if s, _ := b["browseId"].(string); strings.HasPrefix(s, "MPLY") {
				id = s
				return true
			}
		}
		return false
	})
	if id == "" {
		return "", "", ErrNoLyrics
	}
	page, err := api.call(ctx, "browse", map[string]any{"browseId": id})
	if err != nil {
		return "", "", err
	}
	shelf, _ := find(page, "musicDescriptionShelfRenderer").(obj)
	text = runs(get(shelf, "description"))
	if strings.TrimSpace(text) == "" {
		return "", "", ErrNoLyrics
	}
	return text, strings.TrimPrefix(runs(get(shelf, "footer")), "Source: "), nil
}

// TrackNames is the title, artist and album of videoID in the language hl,
// as YouTube Music's queue shows them.
func (a *API) TrackNames(ctx context.Context, videoID, hl string) (title, artist, album string, err error) {
	out, err := a.callIn(ctx, "next", map[string]any{"videoId": videoID}, hl)
	if err != nil {
		return "", "", "", err
	}
	title, artist, album = trackNames(out, videoID)
	return title, artist, album, nil
}

// trackNames reads videoID's names from a next response.
func trackNames(out obj, videoID string) (title, artist, album string) {
	walk(out, func(o obj) bool {
		r, ok := o["playlistPanelVideoRenderer"].(obj)
		if !ok || str(r, "videoId") != videoID {
			return false
		}
		title = runs(r["title"])
		parts := strings.Split(runs(r["longBylineText"]), " • ")
		artist = strings.TrimSpace(parts[0])
		if len(parts) >= 3 {
			album = strings.TrimSpace(parts[1])
		}
		return true
	})
	return title, artist, album
}

// walk calls fn on every object inside o until fn returns true.
func walk(o any, fn func(obj) bool) bool {
	switch v := o.(type) {
	case obj:
		if fn(v) {
			return true
		}
		for _, x := range v {
			if walk(x, fn) {
				return true
			}
		}
	case []any:
		for _, x := range v {
			if walk(x, fn) {
				return true
			}
		}
	}
	return false
}
