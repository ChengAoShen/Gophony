// Package config keeps the user's preferences, as JSON in the app's data
// directory.
package config

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Settings are the user's preferences, kept as JSON in the app's data
// directory.
type Settings struct {
	// CloseToTray hides the main window on close, so music keeps playing.
	CloseToTray bool `json:"closeToTray"`
	// Notifications show the new track when it starts while the main
	// window is in the background.
	Notifications bool `json:"notifications"`
	// TrayTitle shows the playing track next to the menu bar icon (macOS).
	TrayTitle bool `json:"trayTitle"`
	// GlobalShortcuts registers the system-wide playback shortcuts.
	GlobalShortcuts bool `json:"globalShortcuts"`
	// MiniPlayerOnTop keeps the mini player above other windows.
	MiniPlayerOnTop bool `json:"miniPlayerOnTop"`
	// Discord shows what is playing on the user's Discord profile.
	Discord bool `json:"discord"`
	// Lastfm scrobbles to the Last.fm account of LastfmSession, the
	// session Last.fm gave once the user allowed Gophony, as LastfmUser.
	Lastfm        bool   `json:"lastfm"`
	LastfmSession string `json:"lastfmSession,omitempty"`
	LastfmUser    string `json:"lastfmUser,omitempty"`
	// LastfmKey and LastfmSecret are the user's own Last.fm API account,
	// for a build without one of its own.
	LastfmKey    string `json:"lastfmKey,omitempty"`
	LastfmSecret string `json:"lastfmSecret,omitempty"`

	// LyricsColor is the color of the desktop lyrics: "white", "pink",
	// "yellow", "cyan" or "green".
	LyricsColor string `json:"lyricsColor,omitempty"`

	// Proxy is the proxy the app goes through, as scheme://host:port, in
	// place of the system's: "" for the system's (Windows).
	Proxy string `json:"proxy,omitempty"`

	// Appearance is "system", "light" or "dark".
	Appearance string `json:"appearance"`
	// Language is "auto", "en", "zh-CN", "zh-TW", "ja" or "ko".
	Language string `json:"language"`

	// The equalizer: on or off, the preset chosen ("custom" once a band is
	// moved), the gain of each of its ten bands and the preamp, in dB.
	EQEnabled bool        `json:"eqEnabled"`
	EQPreset  string      `json:"eqPreset"`
	EQGains   [10]float64 `json:"eqGains"`
	EQPreamp  float64     `json:"eqPreamp"`
}

// Default is the settings of a new install.
func Default() Settings {
	return Settings{
		CloseToTray:     true,
		Notifications:   true,
		TrayTitle:       false,
		GlobalShortcuts: true,
		MiniPlayerOnTop: true,
		Discord:         true,
		Lastfm:          true,
		Appearance:      "system",
		Language:        "auto",
		EQPreset:        "flat",
	}
}

// Store holds the settings, and saves them, shortly after each change, to
// its file, if it has one.
type Store struct {
	mu        sync.Mutex
	path      string
	s         Settings
	saveTimer *time.Timer
	dirty     bool
}

// New is a store of s that keeps them in memory only, as tests want.
func New(s Settings) *Store { return &Store{s: s} }

// Load reads the settings from settings.json in dir, the app's data
// directory, and keeps them there; with no dir, in memory only.
func Load(dir string) *Store {
	st := &Store{s: Default()}
	if dir == "" {
		return st
	}
	st.path = filepath.Join(dir, "settings.json")
	if data, err := os.ReadFile(st.path); err == nil {
		if err := json.Unmarshal(data, &st.s); err != nil {
			log.Println("settings:", err)
		}
	}
	return st
}

// Get returns the settings.
func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

// Change applies fn to the settings and schedules a debounced save so
// rapid changes (such as dragging equalizer bands) never block the UI.
func (st *Store) Change(fn func(*Settings)) Settings {
	st.mu.Lock()
	fn(&st.s)
	s := st.s
	if st.path != "" {
		st.dirty = true
		if st.saveTimer != nil {
			st.saveTimer.Stop()
		}
		st.saveTimer = time.AfterFunc(250*time.Millisecond, st.Flush)
	}
	st.mu.Unlock()
	return s
}

// Flush writes any pending settings changes to disk immediately.
func (st *Store) Flush() {
	st.mu.Lock()
	if !st.dirty || st.path == "" {
		st.mu.Unlock()
		return
	}
	if st.saveTimer != nil {
		st.saveTimer.Stop()
		st.saveTimer = nil
	}
	s := st.s
	path := st.path
	st.dirty = false
	st.mu.Unlock()

	data, _ := json.MarshalIndent(s, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, path)
	}
}
