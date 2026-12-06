package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Material 3 color schemes made from a seed color, as M3's "tonal spot"
// dynamic color makes them: five tonal palettes (primary, secondary,
// tertiary, neutral, neutral variant), each a hue and a chroma at every
// tone from 0 to 100, and each color role a tone of one of them.
//
// M3 measures color in HCT, whose tone is CIELAB's L*. This builds the
// palettes in CIELAB's LCh, which shares that tone, and so the contrast
// between roles M3 guarantees; hue and chroma are close to HCT's.

// tonal is a palette: a hue and a chroma, at any tone.
type tonal struct{ hue, chroma float64 }

// tone returns the palette's color at tone t (0 black, 100 white), the
// chroma reduced until it fits in sRGB.
func (p tonal) tone(t float64) ui.Color {
	if t <= 0 {
		return ui.RGB(0, 0, 0)
	}
	if t >= 100 {
		return ui.RGB(255, 255, 255)
	}
	h := p.hue * math.Pi / 180
	for c := p.chroma; ; c *= 0.94 {
		r, g, b, ok := labToSRGB(t, c*math.Cos(h), c*math.Sin(h))
		if ok || c < 0.5 {
			return ui.RGB(r, g, b)
		}
	}
}

type palettes struct{ p, s, t, n, nv tonal }

// tonalSpot makes the palettes of M3's default scheme variant.
func tonalSpot(seed ui.Color) palettes {
	_, c, h := srgbToLCh(seed)
	if c < 6 { // a gray seed makes a neutral scheme
		return palettes{tonal{h, 0}, tonal{h, 0}, tonal{h, 0}, tonal{h, 0}, tonal{h, 0}}
	}
	return palettes{
		p:  tonal{h, 40},
		s:  tonal{h, 16},
		t:  tonal{math.Mod(h+60, 360), 26},
		n:  tonal{h, 5},
		nv: tonal{h, 9},
	}
}

// newScheme assigns M3's color roles to their tones.
func newScheme(seed ui.Color, dark bool) scheme {
	// Classic YouTube Red & White / True Dark: pure neutral surfaces with
	// crisp YouTube Red accents — zero pink or purple wash on backgrounds.
	if seed == youtubeSeed {
		return youtubeScheme(dark)
	}
	pl := tonalSpot(seed)
	p, s, t, n, nv := pl.p.tone, pl.s.tone, pl.t.tone, pl.n.tone, pl.nv.tone
	if !dark {
		return scheme{
			Primary: p(40), OnPrimary: p(100), PrimaryContainer: p(90), OnPrimaryContainer: p(10),
			Secondary: s(40), OnSecondary: s(100), SecondaryContainer: s(90), OnSecondaryContainer: s(10),
			Tertiary: t(40), TertiaryContainer: t(90), OnTertiaryContainer: t(10),
			Surface: n(98), OnSurface: n(10), OnSurfaceVariant: nv(30),
			SurfaceDim: n(87), SurfaceBright: n(98),
			ContainerLowest: n(100), ContainerLow: n(96), Container: n(94), ContainerHigh: n(92), ContainerHighest: n(90),
			Outline: nv(50), OutlineVariant: nv(80),
			InverseSurface: n(20), InverseOnSurface: n(95), Scrim: n(0), Shadow: n(0),
		}
	}
	return scheme{
		Primary: p(80), OnPrimary: p(20), PrimaryContainer: p(30), OnPrimaryContainer: p(90),
		Secondary: s(80), OnSecondary: s(20), SecondaryContainer: s(30), OnSecondaryContainer: s(90),
		Tertiary: t(80), TertiaryContainer: t(30), OnTertiaryContainer: t(90),
		Surface: n(6), OnSurface: n(90), OnSurfaceVariant: nv(80),
		SurfaceDim: n(6), SurfaceBright: n(24),
		ContainerLowest: n(4), ContainerLow: n(10), Container: n(12), ContainerHigh: n(17), ContainerHighest: n(22),
		Outline: nv(60), OutlineVariant: nv(30),
		InverseSurface: n(90), InverseOnSurface: n(20), Scrim: n(0), Shadow: n(0),
		Dark: true,
	}
}

// ---- CIELAB (D65) ---------------------------------------------------------

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

const xn, yn, zn = 0.95047, 1.0, 1.08883

func labF(t float64) float64 {
	if t > 216.0/24389 {
		return math.Cbrt(t)
	}
	return (24389.0/27*t + 16) / 116
}

func labFInv(t float64) float64 {
	if t3 := t * t * t; t3 > 216.0/24389 {
		return t3
	}
	return (116*t - 16) / (24389.0 / 27)
}

func srgbToLCh(c ui.Color) (l, ch, h float64) {
	r := srgbToLinear(float64(c.R) / 255)
	g := srgbToLinear(float64(c.G) / 255)
	b := srgbToLinear(float64(c.B) / 255)
	x := 0.4124564*r + 0.3575761*g + 0.1804375*b
	y := 0.2126729*r + 0.7151522*g + 0.0721750*b
	z := 0.0193339*r + 0.1191920*g + 0.9503041*b
	fx, fy, fz := labF(x/xn), labF(y/yn), labF(z/zn)
	l = 116*fy - 16
	a, bb := 500*(fx-fy), 200*(fy-fz)
	ch = math.Hypot(a, bb)
	h = math.Mod(math.Atan2(bb, a)*180/math.Pi+360, 360)
	return
}

// labToSRGB converts a CIELAB color, reporting whether it is in gamut.
func labToSRGB(l, a, b float64) (uint8, uint8, uint8, bool) {
	fy := (l + 16) / 116
	fx, fz := fy+a/500, fy-b/200
	x, y, z := xn*labFInv(fx), yn*labFInv(fy), zn*labFInv(fz)
	lr := 3.2404542*x - 1.5371385*y - 0.4985314*z
	lg := -0.9692660*x + 1.8760108*y + 0.0415560*z
	lb := 0.0556434*x - 0.2040259*y + 1.0572252*z
	ok := lr >= -0.001 && lr <= 1.001 && lg >= -0.001 && lg <= 1.001 && lb >= -0.001 && lb <= 1.001
	conv := func(v float64) uint8 {
		v = linearToSRGB(math.Max(0, math.Min(1, v)))
		return uint8(math.Round(v * 255))
	}
	return conv(lr), conv(lg), conv(lb), ok
}

var youtubeSeed = ui.Hex("#FA2D48")

// youtubeScheme returns the clean refined coral-rose & white (light) and
// coral-rose & true dark (dark) color schemes: neutral crisp surfaces paired
// with a softer Apple-Music-inspired red accent.
func youtubeScheme(dark bool) scheme {
	if !dark {
		return scheme{
			Primary:              ui.Hex("#FA2D48"),
			OnPrimary:            ui.Hex("#FFFFFF"),
			PrimaryContainer:     ui.Hex("#FDECEF"),
			OnPrimaryContainer:   ui.Hex("#B0172D"),
			Secondary:            ui.Hex("#E0243E"),
			OnSecondary:          ui.Hex("#FFFFFF"),
			SecondaryContainer:   ui.Hex("#FCECEF"),
			OnSecondaryContainer: ui.Hex("#C21C35"),
			Tertiary:             ui.Hex("#606060"),
			TertiaryContainer:    ui.Hex("#EFEFEF"),
			OnTertiaryContainer:  ui.Hex("#1F1F1F"),
			Surface:              ui.Hex("#FFFFFF"),
			OnSurface:            ui.Hex("#121214"),
			OnSurfaceVariant:     ui.Hex("#64646A"),
			SurfaceDim:           ui.Hex("#EAEAEF"),
			SurfaceBright:        ui.Hex("#FFFFFF"),
			ContainerLowest:      ui.Hex("#FFFFFF"),
			ContainerLow:         ui.Hex("#F7F7F8"),
			Container:            ui.Hex("#F2F2F4"),
			ContainerHigh:        ui.Hex("#ECECEF"),
			ContainerHighest:     ui.Hex("#E4E4E8"),
			Outline:              ui.Hex("#CFCFD4"),
			OutlineVariant:       ui.Hex("#E6E6EA"),
			InverseSurface:       ui.Hex("#1A1A1D"),
			InverseOnSurface:     ui.Hex("#F5F5F7"),
			Scrim:                ui.RGB(0, 0, 0),
			Shadow:               ui.RGB(0, 0, 0),
		}
	}
	return scheme{
		Primary:              ui.Hex("#FF4D64"),
		OnPrimary:            ui.Hex("#FFFFFF"),
		PrimaryContainer:     ui.Hex("#421922"),
		OnPrimaryContainer:   ui.Hex("#FFD9DF"),
		Secondary:            ui.Hex("#FF7588"),
		OnSecondary:          ui.Hex("#2B0A11"),
		SecondaryContainer:   ui.Hex("#321920"),
		OnSecondaryContainer: ui.Hex("#FFA6B3"),
		Tertiary:             ui.Hex("#A8A8B0"),
		TertiaryContainer:    ui.Hex("#26262A"),
		OnTertiaryContainer:  ui.Hex("#E8E8EC"),
		Surface:              ui.Hex("#111113"),
		OnSurface:            ui.Hex("#F5F5F7"),
		OnSurfaceVariant:     ui.Hex("#A4A4AC"),
		SurfaceDim:           ui.Hex("#111113"),
		SurfaceBright:        ui.Hex("#242428"),
		ContainerLowest:      ui.Hex("#0B0B0D"),
		ContainerLow:         ui.Hex("#17171A"),
		Container:            ui.Hex("#1D1D21"),
		ContainerHigh:        ui.Hex("#25252A"),
		ContainerHighest:     ui.Hex("#2F2F35"),
		Outline:              ui.Hex("#4A4A52"),
		OutlineVariant:       ui.Hex("#2C2C32"),
		InverseSurface:       ui.Hex("#F5F5F7"),
		InverseOnSurface:     ui.Hex("#18181B"),
		Scrim:                ui.RGB(0, 0, 0),
		Shadow:               ui.RGB(0, 0, 0),
		Dark:                 true,
	}
}

// schemeCache keeps the schemes made, since the view asks every frame.
var schemeCache = map[[2]uint32]*scheme{}

func cachedScheme(seed ui.Color, dark bool) *scheme {
	k := [2]uint32{uint32(seed.R)<<16 | uint32(seed.G)<<8 | uint32(seed.B), 0}
	if dark {
		k[1] = 1
	}
	if s, ok := schemeCache[k]; ok {
		return s
	}
	if len(schemeCache) > 64 {
		clear(schemeCache)
	}
	s := newScheme(seed, dark)
	schemeCache[k] = &s
	return &s
}
