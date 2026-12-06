package main

import (
	"gophony/internal/config"
	"math"

	"github.com/egoist/mygo/ui"
)

// The equalizer panel.

// ---- equalizer ------------------------------------------------------------

// equalizerPanel shows the equalizer: on or off, the presets as filter
// chips, a slider for each band and the preamp.
func equalizerPanel(c *ui.Context, s *scheme) {
	st := settings.Get()
	set := func(fn func(*config.Settings)) {
		player.SetEQ(settings.Change(fn))
	}
	ui.Column(c).Padding(0, 20, 20, 20).Gap(14).Children(func() {
		ui.Row(c).Padding(10, 16).Gap(16).Radius(shapeL).Background(s.ContainerHigh).AlignItems(ui.Center).Children(func() {
			text(c, tr("eq.use"), titleMedium, s.OnSurface).Grow(1)
			on := st.EQEnabled
			if m3Switch(c, s, &on, tr("eq.use")).Changed() {
				set(func(x *config.Settings) { x.EQEnabled = on })
			}
		})
		ui.Column(c).Gap(10).Opacity(pick(st.EQEnabled, 1, 0.38)).Children(func() {
			text(c, tr("eq.presets"), titleSmall, s.OnSurfaceVariant)
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for _, p := range eqPresets {
					if filterChip(c, s, tr("eq.preset."+p.ID), st.EQPreset == p.ID).Disabled(!st.EQEnabled).Clicked() {
						set(func(x *config.Settings) { x.EQPreset, x.EQGains = p.ID, p.Gains })
					}
				}
			})
			ui.Row(c).MarginTop(2).AlignItems(ui.Center).Children(func() {
				text(c, tr("eq.bands"), titleSmall, s.OnSurfaceVariant).Grow(1)
				if textButton(c, s, tr("eq.reset")).Disabled(!st.EQEnabled).Clicked() {
					set(func(x *config.Settings) { x.EQPreset, x.EQGains, x.EQPreamp = "flat", [10]float64{}, 0 })
				}
			})
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				for i := range eqBands {
					g := st.EQGains[i]
					if bandSlider(c.Key(i), s, &g, eqBands[i], !st.EQEnabled).Changed() {
						g = math.Round(g*2) / 2
						set(func(x *config.Settings) {
							x.EQGains[i] = g
							x.EQPreset = "custom"
							for _, p := range eqPresets {
								if p.Gains == x.EQGains {
									x.EQPreset = p.ID
								}
							}
						})
					}
				}
			})
			ui.Column(c).MarginTop(2).Gap(2).Children(func() {
				ui.Row(c).Children(func() {
					text(c, tr("eq.preamp"), titleSmall, s.OnSurfaceVariant).Grow(1)
					text(c, dB(st.EQPreamp), labelLarge, s.OnSurface).FontFeatures("tnum")
				})
				pre := st.EQPreamp
				if m3Slider(c.Key("preamp"), s, &pre, -12, 12, tr("eq.preamp"), 18).Disabled(!st.EQEnabled).Changed() {
					pre = math.Round(pre*2) / 2
					set(func(x *config.Settings) { x.EQPreamp = pre })
				}
			})
			text(c, tr("eq.limiter_note"), bodySmall, s.OnSurfaceVariant).Wrap()
		})
	})
}

func dB(v float64) string {
	sign := ""
	if v > 0 {
		sign = "+"
	}
	whole := int(math.Abs(v))
	frac := ""
	if math.Abs(v)-float64(whole) >= 0.5 {
		frac = ".5"
	}
	if v < 0 {
		sign = "−"
	}
	return sign + itoa(whole) + frac + " dB"
}

// bandSlider is a vertical M3 slider for a band of the equalizer, from
// -12 to +12 dB, its active track drawn from 0 dB.
func bandSlider(c *ui.Context, s *scheme, value *float64, label string, disabled bool) ui.Element {
	var sl ui.Element
	ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
		sl = ui.SliderBase(c, value, -12, 12).Vertical().Size(28, 136).PaddingY(10).Label(label + " Hz").
			FocusRing(false).Disabled(disabled)
		active := sl.Hovered() || sl.Dragging()
		halo := sl.AnimateTo("halo", b2f(active && !disabled), motionFade)
		frac := float32((*value + 12) / 24)
		sl.Draw(func(p *ui.Painter, r ui.Rect) {
			x := r.X + r.W/2
			y0, y1 := r.Y, r.Y+r.H
			at := y1 - (y1-y0)*frac
			mid := (y0 + y1) / 2
			p.Fill(ui.Rect{X: x - 2, Y: y0, W: 4, H: y1 - y0}, s.SecondaryContainer, 2)
			top, bot := min(at, mid), max(at, mid)
			p.Fill(ui.Rect{X: x - 2, Y: top, W: 4, H: bot - top}, s.Primary, 2)
			p.Fill(ui.Rect{X: x - 4, Y: mid - 1, W: 8, H: 2}, s.OnSurfaceVariant.Alpha(0.5), 1)
			if halo > 0.01 {
				hr := 18 * halo
				p.Fill(ui.Rect{X: x - hr, Y: at - hr, W: 2 * hr, H: 2 * hr}, s.Primary.Alpha(0.12), hr)
			}
			p.Fill(ui.Rect{X: x - 9, Y: at - 9, W: 18, H: 18}, s.Primary, 9)
		})
		text(c, label, labelSmall, s.OnSurfaceVariant)
	})
	return sl
}
