package main

import (
	"gophony/internal/config"
	"log"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

// nativeMediaSession: on macOS the player's web view shows the track in
// Now Playing itself (WebKit registers it whatever the page does), so the
// bridge passes YouTube Music's media session through and the app adds no
// second entry.
const nativeMediaSession = runtime.GOOS == "darwin"

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// connectNowPlaying shows the track in the system's media controls (Control
// Center, the Windows media flyout, MPRIS) and lets the media keys drive
// the player.
func connectNowPlaying(p *Player) {
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		switch cmd {
		case mygo.MediaPlay:
			p.Play()
		case mygo.MediaPause, mygo.MediaStop:
			p.Pause()
		case mygo.MediaNext:
			p.Next()
		case mygo.MediaPrevious:
			p.Previous()
		case mygo.MediaSeek:
			p.Seek(pos.Seconds())
		}
	})

	if nativeMediaSession {
		return
	}
	p.OnChange(func(c Change) {
		s := c.Cur
		if s.Title == "" {
			mygo.NowPlaying.Clear()
			return
		}
		state := mygo.PlaybackPaused
		if s.Playing {
			state = mygo.PlaybackPlaying
		}
		if c.NewTrack || c.ArtReady || c.Prev.Title != s.Title || c.Prev.Duration != s.Duration {
			title, artist := s.Title, s.Artist
			if s.Ad {
				title, artist = tr("player.ad"), "YouTube Music"
			}
			cmds := mygo.MediaPlay | mygo.MediaPause | mygo.MediaSeek
			if s.HasNext {
				cmds |= mygo.MediaNext
			}
			if s.HasPrevious {
				cmds |= mygo.MediaPrevious
			}
			mygo.NowPlaying.Set(mygo.NowPlayingInfo{
				Title:    title,
				Artist:   artist,
				Album:    s.Album,
				Artwork:  s.Art,
				Duration: seconds(s.Duration),
				Position: seconds(s.Now()),
				State:    state,
				Commands: cmds,
			})
			return
		}
		if c.Prev.Playing != s.Playing || c.Jumped {
			mygo.NowPlaying.SetPlayback(state, seconds(s.Now()))
		}
	})
}

// connectNotifications announces each new track while the main window is
// out of sight, once its cover has arrived (or after a moment without).
// Its state lives on the main thread.
func connectNotifications(p *Player, st *config.Store) {
	var shown string
	var pending *time.Timer
	show := func(s Snapshot) {
		if s.Key() == shown || s.Ad || s.Title == "" || !s.Playing {
			return
		}
		if !st.Get().Notifications || !mygo.NotificationsSupported() {
			return
		}
		if mainWin != nil && mainWin.IsVisible() && mainWin.IsFocused() {
			return
		}
		shown = s.Key()
		sub := s.Artist
		if s.Album != "" && s.Album != s.Title {
			sub += " — " + s.Album
		}
		n := mygo.NewNotification(mygo.NotificationOptions{
			ID:     "now-playing",
			Title:  s.Title,
			Body:   sub,
			Silent: true,
			Group:  "now-playing",
			Image:  s.Art,
		})
		n.OnClick(func() { showMain(); n.Close() })
		go func() {
			if err := n.Show(); err != nil && err != mygo.ErrNotificationsDenied {
				log.Println("notification:", err)
			}
		}()
	}
	p.OnChange(func(c Change) {
		if !c.NewTrack && !c.ArtReady && c.Prev.Playing == c.Cur.Playing {
			return
		}
		mygo.RunOnMain(func() {
			if pending != nil {
				pending.Stop()
				pending = nil
			}
			s := c.Cur
			if s.Art != nil {
				show(s)
				return
			}
			key := s.Key()
			pending = time.AfterFunc(1500*time.Millisecond, func() {
				mygo.RunOnMain(func() {
					if cur := p.Snapshot(); cur.Key() == key {
						show(cur)
					}
				})
			})
		})
	})
}

// registerShortcuts binds the system-wide playback shortcuts.
func registerShortcuts(p *Player) {
	shortcuts := []struct {
		keys, desc string
		fn         func()
	}{
		{"CmdOrCtrl+Alt+P", tr("shortcut.play_pause"), p.PlayPause},
		{"CmdOrCtrl+Alt+Right", tr("shortcut.next"), p.Next},
		{"CmdOrCtrl+Alt+Left", tr("shortcut.previous"), p.Previous},
		{"CmdOrCtrl+Alt+L", tr("shortcut.like"), p.ToggleLike},
		{"CmdOrCtrl+Alt+M", tr("shortcut.mini"), toggleMini},
	}
	for _, s := range shortcuts {
		if err := mygo.GlobalShortcut.RegisterWith(s.keys, mygo.GlobalShortcutOptions{Description: s.desc}, s.fn); err != nil {
			log.Printf("shortcut %s: %v", s.keys, err)
		}
	}
}

func unregisterShortcuts() { mygo.GlobalShortcut.UnregisterAll() }
