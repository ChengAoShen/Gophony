package main

import (
	"gophony/internal/config"
	"testing"
	"time"
)

// waitFor waits, up to two seconds, for ok.
func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out")
}

// englishSettings are the default settings, in English, as most tests
// read the app's words in it.
func englishSettings() config.Settings {
	s := config.Default()
	s.Language = "en"
	return s
}
