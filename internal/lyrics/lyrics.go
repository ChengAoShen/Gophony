// Package lyrics finds a song's lyrics: synced ones from LRCLIB, an open
// database of them, or YouTube Music's own, which are plain.
package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gophony/internal/i18n"
	"gophony/internal/ytm"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Lyrics are a track's words: lines with the time each starts at when
// they are synced, or plain lines.
type Lyrics struct {
	Lines  []Line
	Synced bool
	Source string // who provides them, shown under them
}

type Line struct {
	At   float64 // seconds; 0 for plain lyrics
	Text string
}

// Track is a song as the lyrics are looked up by.
type Track struct {
	VideoID, Title, Artist, Album string
	Duration                      float64 // seconds
}

// HasCJK reports whether s has Chinese, Japanese or Korean in it.
func HasCJK(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}
	return false
}

// ErrNotFound is there being no lyrics for a track.
var ErrNotFound = errors.New("no lyrics for this track")

// Fetch finds the track's lyrics: synced ones from LRCLIB, an open
// database of lyrics, which gets the track's title, artist, album and
// length and nothing else; or else YouTube Music's own, which are plain.
//
// LRCLIB often has several versions of a song's lyrics: for a song titled
// in Chinese, Japanese or Korean, some are romanized (pinyin, romaji),
// which are taken only when there is nothing in the song's own script.
func Fetch(ctx context.Context, api *ytm.API, s Track) (*Lyrics, error) {
	tracks := names(ctx, api, s)
	cjk := anyCJK(tracks)
	for _, t := range tracks {
		if l, err := lrclib(ctx, t, true, cjk); err == nil && l.Synced {
			return l, nil
		}
	}
	if l, err := ytmLyrics(ctx, api, s.VideoID); err == nil {
		return l, nil
	}
	for _, t := range tracks {
		if l, err := lrclib(ctx, t, false, cjk); err == nil {
			return l, nil
		}
	}
	return nil, ErrNotFound
}

// names is the track as LRCLIB may know it: by its names in the
// language of its artist first, then as the player shows it. The page
// shows them in the account's language, and YouTube Music gives many
// Chinese, Japanese and Korean artists a Latin name in English (周传雄 is
// "Steve Chou", 青花 "青花 - Qing Hua"), under which LRCLIB has the
// lyrics in pinyin if at all. The names in the language of the app, when
// it is Chinese, Japanese or Korean, else in Chinese for a track named in
// those scripts, are the artist's own.
func names(ctx context.Context, api *ytm.API, s Track) []Track {
	hl := i18n.Current()
	if !strings.HasPrefix(hl, "zh") && hl != "ja" && hl != "ko" {
		if !HasCJK(s.Title + s.Artist) {
			return []Track{s}
		}
		hl = "zh-CN"
	}
	if s.VideoID == "" || api == nil {
		return []Track{s}
	}
	title, artist, album, err := api.TrackNames(ctx, s.VideoID, hl)
	if err != nil || title == "" || artist == "" || title == s.Title && artist == s.Artist {
		return []Track{s}
	}
	n := s
	n.Title, n.Artist = title, artist
	if s.Album != "" && album != "" {
		n.Album = album
	}
	return []Track{n, s}
}

// anyCJK reports whether any of the track's names is in Chinese,
// Japanese or Korean: its lyrics then are too.
func anyCJK(tracks []Track) bool {
	for _, t := range tracks {
		if HasCJK(t.Title + t.Artist) {
			return true
		}
	}
	return false
}

// romanized reports whether rec's lyrics are the song's in Latin letters:
// the song is named in Chinese, Japanese or Korean (cjk), and its lyrics
// have none of their letters.
func (rec lrcRecord) romanized(cjk bool) bool {
	text := rec.SyncedLyrics + rec.PlainLyrics
	return strings.TrimSpace(text) != "" && cjk && !HasCJK(text)
}

// lrclibBase is LRCLIB's API.
var lrclibBase = "https://lrclib.net/api"

var client = &http.Client{Timeout: 8 * time.Second}

type lrcRecord struct {
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

// lrclib finds the track's lyrics on LRCLIB; with original, none that are
// romanized for a track named in Chinese, Japanese or Korean (cjk).
func lrclib(ctx context.Context, s Track, original, cjk bool) (*Lyrics, error) {
	if s.Title == "" || s.Artist == "" {
		return nil, ErrNotFound
	}
	artist := strings.TrimSpace(strings.Split(s.Artist, " • ")[0])
	q := url.Values{"track_name": {s.Title}, "artist_name": {artist}}
	if s.Album != "" {
		q.Set("album_name", s.Album)
	}
	if s.Duration > 0 {
		q.Set("duration", strconv.Itoa(int(math.Round(s.Duration))))
	}
	usable := func(r lrcRecord) bool {
		if r.Instrumental || r.SyncedLyrics == "" && r.PlainLyrics == "" {
			return false
		}
		if s.Duration > 0 && r.Duration > 0 && math.Abs(r.Duration-s.Duration) > 4 {
			return false
		}
		return !original || !r.romanized(cjk)
	}
	var rec lrcRecord
	err := getJSON(ctx, lrclibBase+"/get?"+q.Encode(), &rec)
	if err != nil || !usable(rec) || rec.SyncedLyrics == "" {
		// The match has no synced lyrics, or none of use: search, for a
		// title spelled a little differently, and take synced lyrics over
		// plain ones; then search the words of the title and artist.
		got := usable(rec) && err == nil
		for _, q := range []url.Values{
			{"track_name": {s.Title}, "artist_name": {artist}},
			{"q": {s.Title + " " + artist}},
		} {
			var recs []lrcRecord
			if err := getJSON(ctx, lrclibBase+"/search?"+q.Encode(), &recs); err != nil {
				continue
			}
			for _, r := range recs {
				if usable(r) && (!got || r.SyncedLyrics != "" && rec.SyncedLyrics == "") {
					rec, got = r, true
				}
			}
			if got && rec.SyncedLyrics != "" {
				break
			}
		}
		if !got {
			return nil, ErrNotFound
		}
	}
	if rec.SyncedLyrics != "" {
		if lines := ParseLRC(rec.SyncedLyrics); len(lines) > 0 {
			return &Lyrics{Lines: lines, Synced: true, Source: "LRCLIB"}, nil
		}
	}
	if rec.PlainLyrics != "" {
		return &Lyrics{Lines: plainLines(rec.PlainLyrics), Source: "LRCLIB"}, nil
	}
	return nil, ErrNotFound
}

// UserAgent names the app to LRCLIB, as it asks; the app sets it.
var UserAgent = "Gophony"

func getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

var lrcTag = regexp.MustCompile(`\[(\d+):(\d+(?:[.:]\d+)?)\]`)

// ParseLRC reads LRC: lines led by one or more [mm:ss.xx] times.
func ParseLRC(s string) []Line {
	var out []Line
	for _, raw := range strings.Split(s, "\n") {
		tags := lrcTag.FindAllStringSubmatchIndex(raw, -1)
		if len(tags) == 0 {
			continue
		}
		text := strings.TrimSpace(raw[tags[len(tags)-1][1]:])
		for _, t := range tags {
			m, _ := strconv.Atoi(raw[t[2]:t[3]])
			sec, _ := strconv.ParseFloat(strings.Replace(raw[t[4]:t[5]], ":", ".", 1), 64)
			out = append(out, Line{At: float64(m)*60 + sec, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	// Drop empty lines at the start; keep others, which mark pauses.
	for len(out) > 0 && out[0].Text == "" {
		out = out[1:]
	}
	return out
}

func plainLines(s string) []Line {
	var out []Line
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		out = append(out, Line{Text: strings.TrimSpace(l)})
	}
	return out
}

// LineAt returns the index of the synced line playing at t, -1 before
// the first.
func (l *Lyrics) LineAt(t float64) int {
	return sort.Search(len(l.Lines), func(i int) bool { return l.Lines[i].At > t }) - 1
}

// Version is one of a track's lyrics, for the user to pick when the
// one chosen for them is not the one they want.
type Version struct {
	Lyrics    *Lyrics
	Preview   string // a line of it, to tell the versions apart
	Romanized bool   // in Latin letters, for a song in Chinese, Japanese or Korean
}

// maxVersions is as many versions as the menu lists.
const maxVersions = 8

// Versions lists the track's lyrics: LRCLIB's of its length, the
// same text once (it often has a song several times, a few milliseconds
// apart), synced first and romanized last; then YouTube Music's.
func Versions(ctx context.Context, api *ytm.API, s Track) ([]Version, error) {
	var out []Version
	var lrcErr error
	tracks := names(ctx, api, s)
	cjk := anyCJK(tracks)
	if s.Title != "" && s.Artist != "" {
		// Under each of its names, those in its artist's language first.
		var recs []lrcRecord
		for _, t := range tracks {
			artist := strings.TrimSpace(strings.Split(t.Artist, " • ")[0])
			var got []lrcRecord
			q := url.Values{"track_name": {t.Title}, "artist_name": {artist}}
			if err := getJSON(ctx, lrclibBase+"/search?"+q.Encode(), &got); err != nil {
				lrcErr = err
			}
			recs = append(recs, got...)
		}
		seen := map[string]bool{}
		var synced, plain, roman []Version
		for _, r := range recs {
			if r.Instrumental || r.SyncedLyrics == "" && r.PlainLyrics == "" {
				continue
			}
			if s.Duration > 0 && math.Abs(r.Duration-s.Duration) > 4 {
				continue
			}
			var l *Lyrics
			if r.SyncedLyrics != "" {
				if lines := ParseLRC(r.SyncedLyrics); len(lines) > 0 {
					l = &Lyrics{Lines: lines, Synced: true, Source: "LRCLIB"}
				}
			}
			if l == nil && r.PlainLyrics != "" {
				l = &Lyrics{Lines: plainLines(r.PlainLyrics), Source: "LRCLIB"}
			}
			if l == nil {
				continue
			}
			sig := signature(l)
			if seen[sig] {
				continue
			}
			seen[sig] = true
			v := Version{Lyrics: l, Preview: preview(l), Romanized: r.romanized(cjk)}
			switch {
			case v.Romanized:
				roman = append(roman, v)
			case l.Synced:
				synced = append(synced, v)
			default:
				plain = append(plain, v)
			}
		}
		out = append(append(append(out, synced...), plain...), roman...)
	}
	if len(out) > maxVersions-1 {
		out = out[:maxVersions-1]
	}
	if l, err := ytmLyrics(ctx, api, s.VideoID); err == nil {
		out = append(out, Version{Lyrics: l, Preview: preview(l)})
	}
	if len(out) == 0 {
		if lrcErr != nil {
			return nil, lrcErr
		}
		return nil, ErrNotFound
	}
	return out, nil
}

// signature is the words of l, without timing, spacing or case: two
// versions with the same are the same lyrics.
func signature(l *Lyrics) string {
	var b strings.Builder
	for _, ln := range l.Lines {
		for _, r := range strings.ToLower(ln.Text) {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// preview is a line of l that says what it is: the first that isn't
// credits ("作词 : …", "Lyrics by …"), cut short.
func preview(l *Lyrics) string {
	first := ""
	for _, ln := range l.Lines {
		t := strings.TrimSpace(ln.Text)
		if t == "" {
			continue
		}
		if first == "" {
			first = t
		}
		if strings.ContainsAny(t, ":：") {
			continue
		}
		first = t
		break
	}
	if r := []rune(first); len(r) > 42 {
		first = string(r[:41]) + "…"
	}
	return first
}

// ytmLyrics are YouTube Music's own lyrics of videoID, which are plain.
func ytmLyrics(ctx context.Context, api *ytm.API, videoID string) (*Lyrics, error) {
	text, src, err := api.Lyrics(ctx, videoID)
	if errors.Is(err, ytm.ErrNoLyrics) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &Lyrics{Lines: plainLines(text), Source: src}, nil
}
