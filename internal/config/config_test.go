package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsDebounceAndFlush(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	st := Load(dir)
	st.Change(func(s *Settings) { s.Appearance = "dark"; s.EQPreamp = 3.5 })
	if got := st.Get(); got.Appearance != "dark" || got.EQPreamp != 3.5 {
		t.Fatalf("immediate memory update failed: %+v", got)
	}
	st.Flush()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("settings file not written after Flush: %v", err)
	}
	var loaded Settings
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("invalid json written: %v", err)
	}
	if loaded.Appearance != "dark" || loaded.EQPreamp != 3.5 {
		t.Fatalf("unexpected persisted settings: %+v", loaded)
	}
}
