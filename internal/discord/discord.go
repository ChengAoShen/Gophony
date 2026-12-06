// Package discord shows what is playing on the user's Discord profile
// ("Listening to" the song, its artist, its cover, the time left), through
// the Discord app's local socket, as Discord's Rich Presence does. Nothing
// leaves the machine but to the Discord app the user runs; without it,
// nothing happens.
package discord

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"os"
	"sync"
	"time"
)

const appName = "Gophony"

// Song is what plays, as the profile shows it.
type Song struct {
	// Key tells one play of a song from another.
	Key                                    string
	VideoID, Title, Artist, Album, Artwork string
	Position, Duration                     float64 // seconds; Position as of now
	Playing, Ad                            bool
}

// appID is Gophony's application in Discord's developer portal:
// its name and logo are what Discord shows.
const appID = "1578983530917269567"

const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
	opPing      = 3
	opPong      = 4
)

// Presence is the profile's status, kept in step with the song.
type Presence struct {
	kick chan struct{}

	mu   sync.Mutex
	conn io.ReadWriteCloser

	// What was shown last, to send only what changes: Discord takes five
	// updates in 20 seconds.
	shownKey   string
	shownStart int64
	shownAt    time.Time
}

// New is a presence that shows nothing yet.
func New() *Presence { return &Presence{kick: make(chan struct{}, 1)} }

// Update asks for the presence to follow the song and the setting now.
func (d *Presence) Update() {
	select {
	case d.kick <- struct{}{}:
	default:
	}
}

// Run keeps the presence in step with now's song, while on, from a
// goroutine of its own.
func (d *Presence) Run(now func() (song Song, on bool)) {
	retry := time.NewTicker(20 * time.Second)
	defer retry.Stop()
	var later <-chan time.Time
	for {
		select {
		case <-d.kick:
		case <-retry.C:
		case <-later:
			later = nil
		}
		if wait := d.sync(now()); wait > 0 && later == nil {
			later = time.After(wait)
		}
	}
}

// sync shows snap, or nothing; it returns how long to wait before it can
// send what changed, when Discord's limit holds it back.
func (d *Presence) sync(snap Song, on bool) time.Duration {
	show := on && snap.Playing && !snap.Ad && snap.Title != ""
	if !on {
		d.disconnect()
		return 0
	}
	key, start := "", int64(0)
	if show {
		key = snap.Key
		start = time.Now().UnixMilli() - int64(snap.Position*1000)
	}
	d.mu.Lock()
	same := key == d.shownKey && (key == "" || math.Abs(float64(start-d.shownStart)) < 2000)
	since := time.Since(d.shownAt)
	d.mu.Unlock()
	if same && d.connected() {
		return 0
	}
	if since < 4*time.Second {
		return 4*time.Second - since
	}
	if !d.connected() {
		if !show {
			return 0 // nothing to clear
		}
		if err := d.connect(); err != nil {
			return 0 // Discord isn't running; try again later
		}
	}
	var act any
	if show {
		act = activity(snap, start)
	}
	if err := d.send(opFrame, map[string]any{
		"cmd":   "SET_ACTIVITY",
		"nonce": time.Now().Format(time.RFC3339Nano),
		"args":  map[string]any{"pid": os.Getpid(), "activity": act},
	}); err != nil {
		d.disconnect()
		return 0
	}
	d.mu.Lock()
	d.shownKey, d.shownStart, d.shownAt = key, start, time.Now()
	d.mu.Unlock()
	return 0
}

// activity is what the profile shows of snap: listening to the
// song, by the artist, with its cover and the time it ends.
func activity(snap Song, start int64) map[string]any {
	a := map[string]any{
		"type":    2, // Listening
		"details": clip(snap.Title, 128),
		"state":   clip(snap.Artist, 128),
		// The status line, in the member list and on the profile, says
		// "Listening to <the song>", not "Listening to Gophony".
		"status_display_type": 2, // details
	}
	if a["state"] == "" {
		a["state"] = appName
	}
	ts := map[string]any{"start": start}
	if snap.Duration > 0 {
		ts["end"] = start + int64(snap.Duration*1000)
	}
	a["timestamps"] = ts
	assets := map[string]any{"small_image": "logo", "small_text": appName, "large_image": "logo"}
	// The cover, by its address: Discord fetches it. Too long an address
	// it refuses; the video's thumbnail is short.
	if art := snap.Artwork; art != "" && len(art) <= 256 {
		assets["large_image"] = art
	} else if snap.VideoID != "" {
		assets["large_image"] = "https://i.ytimg.com/vi/" + snap.VideoID + "/hqdefault.jpg"
	}
	if snap.Album != "" {
		assets["large_text"] = clip(snap.Album, 128)
	}
	a["assets"] = assets
	if snap.VideoID != "" {
		a["buttons"] = []map[string]string{{
			"label": "Listen on YouTube Music",
			"url":   "https://music.youtube.com/watch?v=" + snap.VideoID,
		}}
	}
	return a
}

// clip shortens s to at most n bytes, on a rune boundary.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func (d *Presence) connected() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.conn != nil
}

// connect opens Discord's socket and says hello as Gophony.
func (d *Presence) connect() error {
	conn, err := dial()
	if err != nil {
		return err
	}
	d.mu.Lock()
	d.conn = conn
	d.shownKey, d.shownStart = "\x00none", 0
	d.mu.Unlock()
	if err := d.send(opHandshake, map[string]any{"v": 1, "client_id": appID}); err != nil {
		d.disconnect()
		return err
	}
	// The first answer is READY, or a close with the reason.
	op, body, err := readFrame(conn)
	if err != nil || op == opClose {
		if err == nil {
			err = errors.New(string(body))
		}
		log.Println("discord:", err)
		d.disconnect()
		return err
	}
	go d.read(conn)
	return nil
}

// read answers Discord's pings and notices the socket closing.
func (d *Presence) read(conn io.ReadWriteCloser) {
	for {
		op, body, err := readFrame(conn)
		if err != nil || op == opClose {
			d.mu.Lock()
			if d.conn == conn {
				d.conn = nil
			}
			d.mu.Unlock()
			conn.Close()
			return
		}
		if op == opPing {
			d.mu.Lock()
			if d.conn == conn {
				_ = writeFrame(conn, opPong, body)
			}
			d.mu.Unlock()
		}
	}
}

func (d *Presence) disconnect() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		d.conn.Close()
		d.conn = nil
	}
	d.shownKey = ""
}

func (d *Presence) send(op uint32, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return errors.New("discord: not connected")
	}
	return writeFrame(d.conn, op, b)
}

// A frame is its opcode and its length, little-endian, then its JSON.
func writeFrame(w io.Writer, op uint32, body []byte) error {
	buf := make([]byte, 8+len(body))
	binary.LittleEndian.PutUint32(buf[0:], op)
	binary.LittleEndian.PutUint32(buf[4:], uint32(len(body)))
	copy(buf[8:], body)
	_, err := w.Write(buf)
	return err
}

func readFrame(r io.Reader) (uint32, []byte, error) {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.LittleEndian.Uint32(head[4:])
	if n > 1<<20 {
		return 0, nil, errors.New("discord: frame too large")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return binary.LittleEndian.Uint32(head[:4]), body, nil
}
