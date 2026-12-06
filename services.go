package main

import (
	"gophony/internal/config"
	"gophony/internal/discord"
	"gophony/internal/lastfm"

	"github.com/egoist/mygo"
)

// The services that follow the player: Discord's status and Last.fm's
// scrobbles.

// presence is the Discord status, while Settings › Discord is on.
var presence = discord.New()

// discordSong is snap as Discord shows it.
func discordSong(snap Snapshot) discord.Song {
	return discord.Song{
		Key: snap.Key(), VideoID: snap.VideoID, Title: snap.Title, Artist: snap.Artist, Album: snap.Album, Artwork: snap.Artwork,
		Position: snap.Now(), Duration: snap.Duration, Playing: snap.Playing, Ad: snap.Ad,
	}
}

// startServices starts the services, following p.
func startServices(p *Player) {
	// Discord follows the player: a new track, a pause, a seek.
	go presence.Run(func() (discord.Song, bool) { return discordSong(p.Snapshot()), settings.Get().Discord })
	p.OnChange(func(Change) { presence.Update() })
	go scrobbler.Run(func() (lastfm.Play, string) {
		s := settings.Get()
		if !s.Lastfm {
			return lastfm.Play{}, ""
		}
		return lastfmPlay(p.Snapshot()), s.LastfmSession
	})
}

// scrobbler scrobbles to the Last.fm account in Settings.
var scrobbler = newScrobbler(lastfm.New)

// newScrobbler makes the scrobbler, with newFn, with the hooks that keep its
// account in Settings.
func newScrobbler(newFn func(lastfm.Hooks) *lastfm.Scrobbler) *lastfm.Scrobbler {
	return newFn(lastfm.Hooks{
		Credentials: func() (string, string) {
			s := settings.Get()
			return s.LastfmKey, s.LastfmSecret
		},
		SetSession: func(key, user string) {
			settings.Change(func(s *config.Settings) {
				s.LastfmSession, s.LastfmUser = key, user
				if key != "" {
					s.Lastfm = true
				}
			})
		},
		Changed: func() {
			mygo.RunOnMain(func() {
				if mainWin != nil {
					mainWin.Invalidate()
				}
			})
		},
		Open: func(url string) { mygo.Shell.OpenExternal(url) },
	})
}

// lastfmPlay is snap as a scrobble takes it.
func lastfmPlay(snap Snapshot) lastfm.Play {
	settled, _ := snap.MetaSettled()
	return lastfm.Play{
		Key: snap.Key(), Title: snap.Title, Artist: snap.Artist, Album: snap.Album,
		Position: snap.Now(), Duration: snap.Duration, Playing: snap.Playing, Buffering: snap.Buffering,
		Ad: snap.Ad, Settled: settled,
	}
}
