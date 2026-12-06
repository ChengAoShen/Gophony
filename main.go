// Gophony is a fast, native desktop client for YouTube Music, built with
// MyGo. Its interface is native UI that MyGo draws on the GPU, in the
// manner of Apple Music; the music plays in YouTube Music's own player, in
// a hidden window, so the user's account, Premium and history work as they
// do on the web. Media keys, Now Playing, a tray, global shortcuts and a
// mini player come with it.
package main

import (
	_ "embed"

	"gophony/internal/app"
)

// icon is the app's icon, which the build also gives the app's bundle and
// installers.
//
//go:embed resources/icon.png
var icon []byte

func main() { app.Main(icon) }
