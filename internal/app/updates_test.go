package app

import (
	"gophony/internal/config"
	"gophony/internal/ytm"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A new version shows as a card at the foot of the drawer, which offers to
// download it, says how far the download got, then offers to restart.
func TestUpdateCard(t *testing.T) {
	settings = config.New(englishSettings())
	defer func() { updates.stage, updates.found, updates.progress = updateIdle, nil, 0 }()
	p := testPlayer()
	player = p
	a := newNativeApp(p, &ytm.API{})
	tt := ui.NewTester(a.view, 1100, 800)
	tt.Frame()
	if tt.HasText("Update") {
		t.Fatal("an update card with no update")
	}
	updates.found, updates.stage = &mygo.Update{Version: "0.3.0"}, updateAvailable
	tt.Frame()
	if !tt.HasText("Gophony 0.3.0 is available") || !tt.HasText("Update") {
		t.Fatalf("no update card: %q", tt.Texts())
	}
	updates.stage, updates.progress = updateDownloading, 0.42
	tt.Frame()
	if !tt.HasText("Downloading… 42%") {
		t.Fatalf("no progress: %q", tt.Texts())
	}
	updates.stage = updateReady
	tt.Frame()
	if !tt.HasText("Restart to update") {
		t.Fatalf("no restart: %q", tt.Texts())
	}
}
