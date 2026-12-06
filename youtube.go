package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// youtubeTarget is a playable track or playlist parsed from a YouTube or
// YouTube Music URL pasted into the search bar.
type youtubeTarget struct {
	VideoID      string
	PlaylistID   string
	StartSeconds float64
}

var (
	ytVideoIDRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	ytPlaylistIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{2,}$`)
	ytTimePartRe   = regexp.MustCompile(`(?i)(\d+)([hms])`)
)

// parseYouTubeURL recognizes youtube.com, music.youtube.com, m.youtube.com and
// youtu.be links (watch, shorts, live, embed, playlist) and returns the video
// or playlist they point to.
func parseYouTubeURL(raw string) (youtubeTarget, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return youtubeTarget{}, false
	}
	if !strings.Contains(s, "://") {
		lower := strings.ToLower(s)
		if strings.HasPrefix(lower, "youtube.com/") ||
			strings.HasPrefix(lower, "www.youtube.com/") ||
			strings.HasPrefix(lower, "music.youtube.com/") ||
			strings.HasPrefix(lower, "m.youtube.com/") ||
			strings.HasPrefix(lower, "youtu.be/") {
			s = "https://" + s
		} else {
			return youtubeTarget{}, false
		}
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return youtubeTarget{}, false
	}
	host := strings.ToLower(u.Hostname())
	q := u.Query()
	var out youtubeTarget
	if list := q.Get("list"); ytPlaylistIDRe.MatchString(list) {
		out.PlaylistID = list
	}
	switch host {
	case "youtu.be":
		seg := strings.Trim(u.Path, "/")
		if i := strings.IndexByte(seg, '/'); i >= 0 {
			seg = seg[:i]
		}
		if ytVideoIDRe.MatchString(seg) {
			out.VideoID = seg
		}
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		path := strings.Trim(u.Path, "/")
		parts := strings.Split(path, "/")
		switch {
		case path == "watch":
			if v := q.Get("v"); ytVideoIDRe.MatchString(v) {
				out.VideoID = v
			}
		case len(parts) >= 2 && (parts[0] == "shorts" || parts[0] == "live" || parts[0] == "embed"):
			if ytVideoIDRe.MatchString(parts[1]) {
				out.VideoID = parts[1]
			}
		case path == "playlist":
			// Playlist-only URL; out.PlaylistID was already parsed above.
		}
	default:
		return youtubeTarget{}, false
	}
	if out.VideoID == "" && out.PlaylistID == "" {
		return youtubeTarget{}, false
	}
	if t := q.Get("t"); t != "" {
		out.StartSeconds = parseYouTubeTime(t)
	} else if st := q.Get("start"); st != "" {
		out.StartSeconds = parseYouTubeTime(st)
	}
	return out, true
}

// parseYouTubeTime parses YouTube's t/start query parameter ("90", "90s", "1m30s", "1h2m3s").
func parseYouTubeTime(s string) float64 {
	s = strings.TrimSpace(s)
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return float64(n)
	}
	matches := ytTimePartRe.FindAllStringSubmatch(s, -1)
	if len(matches) == 0 {
		return 0
	}
	var total float64
	for _, m := range matches {
		v, err := strconv.Atoi(m[1])
		if err != nil || v < 0 {
			continue
		}
		switch strings.ToLower(m[2]) {
		case "h":
			total += float64(v * 3600)
		case "m":
			total += float64(v * 60)
		case "s":
			total += float64(v)
		}
	}
	return total
}

// watchEndpointJSON builds a YouTube Music watchEndpoint JSON payload for a target video.
func (t youtubeTarget) watchEndpointJSON() string {
	if t.VideoID == "" {
		return ""
	}
	ep := map[string]any{"videoId": t.VideoID}
	if t.PlaylistID != "" {
		ep["playlistId"] = t.PlaylistID
	}
	if t.StartSeconds > 0 {
		ep["startTimeSeconds"] = int(t.StartSeconds)
	}
	b, _ := json.Marshal(map[string]any{"watchEndpoint": ep})
	return string(b)
}

// browseID returns the YouTube Music browseId for a playlist-only target.
func (t youtubeTarget) browseID() string {
	if t.PlaylistID == "" {
		return ""
	}
	if strings.HasPrefix(t.PlaylistID, "VL") || strings.HasPrefix(t.PlaylistID, "OLAK") || strings.HasPrefix(t.PlaylistID, "MPRE") {
		return t.PlaylistID
	}
	return "VL" + t.PlaylistID
}

// youtubeWatchURL returns the YouTube watch URL for a track at posSec.
func youtubeWatchURL(videoID string, posSec float64) string {
	if videoID == "" {
		return ""
	}
	u := "https://www.youtube.com/watch?v=" + url.QueryEscape(videoID)
	if sec := int(posSec); sec >= 3 {
		u += fmt.Sprintf("&t=%ds", sec)
	}
	return u
}
