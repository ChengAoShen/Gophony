package ytm

import (
	"encoding/json"
	"os"
	"testing"
)

// The names of a track in Chinese, from YouTube Music's queue, signed out:
// 周传雄's 青花, which in English is Steve Chou's "青花 - Qing Hua".
func TestTrackNames(t *testing.T) {
	b, err := os.ReadFile("testdata/next_zh.json")
	if err != nil {
		t.Fatal(err)
	}
	var out obj
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	title, artist, album := trackNames(out, "wGCHdoxR-cM")
	if title != "青花" || artist != "周传雄" || album != "蓝色土耳其" {
		t.Fatalf("names = %q, %q, %q", title, artist, album)
	}
}
