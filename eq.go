package main

import (
	"encoding/json"
	"gophony/internal/config"
)

// The equalizer's bands, in Hz, as bridge.js builds them.
var eqBands = [10]string{"32", "64", "125", "250", "500", "1K", "2K", "4K", "8K", "16K"}

// eqPreset is a curve of the equalizer, in dB per band.
type eqPreset struct {
	ID, Name string
	Gains    [10]float64
}

var eqPresets = []eqPreset{
	{"flat", "Flat", [10]float64{}},
	{"bass", "Bass Boost", [10]float64{6, 5, 4, 2, 0.5, 0, 0, 0, 0, 0}},
	{"treble", "Treble Boost", [10]float64{0, 0, 0, 0, 0, 0.5, 2, 3.5, 5, 6}},
	{"vocal", "Vocal", [10]float64{-2, -2, -1, 1, 3, 3.5, 3, 1.5, 0, -1}},
	{"pop", "Pop", [10]float64{-1, 1, 3, 4, 3, 0, -1, -1, 0, 1}},
	{"rock", "Rock", [10]float64{4.5, 3.5, 2, 0, -1, -0.5, 1, 2.5, 3.5, 4}},
	{"electronic", "Electronic", [10]float64{5, 4, 1.5, 0, -2, 1, 0.5, 1.5, 4, 5}},
	{"hiphop", "Hip-Hop", [10]float64{5, 4.5, 2, 3, -1, -1, 1, -0.5, 1.5, 2.5}},
	{"jazz", "Jazz", [10]float64{3, 2, 1, 2, -1.5, -1.5, 0, 1, 2, 3}},
	{"classical", "Classical", [10]float64{4, 3, 2, 1.5, -1, -1, 0, 2, 3, 3.5}},
	{"acoustic", "Acoustic", [10]float64{4, 3.5, 2.5, 1, 1.5, 1.5, 2.5, 3, 2.5, 1.5}},
	{"night", "Late Night", [10]float64{-3, -2, -1, 0, 1, 2, 2, 1, -1, -2}},
}

func presetGains(id string) ([10]float64, bool) {
	for _, p := range eqPresets {
		if p.ID == id {
			return p.Gains, true
		}
	}
	return [10]float64{}, false
}

// SetEQ sends the equalizer's settings to the player page.
func (p *Player) SetEQ(s config.Settings) {
	cfg, _ := json.Marshal(map[string]any{
		"enabled": s.EQEnabled,
		"gains":   s.EQGains,
		"preamp":  s.EQPreamp,
	})
	p.exec("setEQ(" + string(cfg) + ")")
}
