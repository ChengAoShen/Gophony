package main

import (
	"gophony/internal/discord"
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
	go lastfm.run(p)
}
