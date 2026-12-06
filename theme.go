package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Material Design 3 tokens: the color roles of a scheme made from the
// app's seed color (a warm red), the elevation, shape, type and motion
// scales, and the state layers, as m3.material.io specifies them.

// scheme holds the M3 color roles.
type scheme struct {
	Primary, OnPrimary, PrimaryContainer, OnPrimaryContainer         ui.Color
	Secondary, OnSecondary, SecondaryContainer, OnSecondaryContainer ui.Color
	Tertiary, TertiaryContainer, OnTertiaryContainer                 ui.Color
	Surface, OnSurface, OnSurfaceVariant                             ui.Color
	SurfaceDim, SurfaceBright                                        ui.Color
	ContainerLowest, ContainerLow, Container, ContainerHigh          ui.Color
	ContainerHighest                                                 ui.Color
	Outline, OutlineVariant                                          ui.Color
	InverseSurface, InverseOnSurface, Scrim, Shadow                  ui.Color
	Dark                                                             bool
}

// schemeFor returns the app's one scheme, from its seed, light or dark as
// the appearance setting says, or as the system is (systemDark).
func schemeFor(systemDark bool) *scheme {
	appearance := "system"
	if settings != nil {
		appearance = settings.Get().Appearance
	}
	dark := systemDark
	switch appearance {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	return cachedScheme(youtubeSeed, dark)
}

type roleKey int

// roles lists the scheme's colors, for animating them all.
func (s *scheme) roles() []*ui.Color {
	return []*ui.Color{
		&s.Primary, &s.OnPrimary, &s.PrimaryContainer, &s.OnPrimaryContainer,
		&s.Secondary, &s.OnSecondary, &s.SecondaryContainer, &s.OnSecondaryContainer,
		&s.Tertiary, &s.TertiaryContainer, &s.OnTertiaryContainer,
		&s.Surface, &s.OnSurface, &s.OnSurfaceVariant, &s.SurfaceDim, &s.SurfaceBright,
		&s.ContainerLowest, &s.ContainerLow, &s.Container, &s.ContainerHigh, &s.ContainerHighest,
		&s.Outline, &s.OutlineVariant, &s.InverseSurface, &s.InverseOnSurface,
	}
}

// mixScheme blends two color schemes at t in [0, 1] in Oklab space so a shared
// control bar stays locked frame-for-frame to a panel transition.
func mixScheme(a, b *scheme, t float32) *scheme {
	if t <= 0.001 {
		return a
	}
	if t >= 0.999 {
		return b
	}
	out := *a
	if t > 0.5 {
		out.Dark = b.Dark
	}
	ar, br, or := a.roles(), b.roles(), out.roles()
	for i := range or {
		*or[i] = ar[i].MixOklab(*br[i], t)
	}
	return &out
}

// m3 eases the window's colors to the scheme the settings ask for, over
// durSlow in Oklab, and gives MyGo's built-in widgets the same roles.
func m3(c *ui.Context, at ui.Element) *scheme {
	target := schemeFor(c.Theme().Dark)
	s := *target
	for i, r := range s.roles() {
		*r = at.AnimateColor(roleKey(i), *r, motionColor)
	}
	t := *c.Theme()
	t.Dark = s.Dark
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = s.Surface, s.ContainerHigh, s.ContainerHighest, s.ContainerHighest
	t.Text, t.TextMuted, t.Border = s.OnSurface, s.OnSurfaceVariant, s.OutlineVariant
	t.Accent, t.AccentText = s.Primary, s.OnPrimary
	t.AccentHover = s.OnPrimary.Alpha(stateHover).Over(s.Primary)
	t.AccentPressed = s.OnPrimary.Alpha(statePressed).Over(s.Primary)
	t.Focus = s.Primary
	t.Selection = s.Primary.Alpha(0.24)
	t.Inverse, t.InverseText = s.InverseSurface, s.InverseOnSurface
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 10,
		ThumbWidth: 5,
		MinLength:  28,
		Thumb:      s.OnSurface.Alpha(0.16),
		Hover:      s.OnSurface.Alpha(0.32),
		Active:     s.OnSurface.Alpha(0.46),
	}
	c.SetTheme(&t)
	return &s
}

// State layers: the content color over the container, at these opacities.
const (
	stateHover   = 0.08
	stateFocus   = 0.10
	statePressed = 0.10
	stateDragged = 0.16
)

// layer returns the container with the state layer of the element's state
// in the content color.
func layer(e ui.Element, container, content ui.Color) ui.Color {
	switch {
	case e.Pressed():
		return content.Alpha(statePressed).Over(container)
	case e.Hovered():
		return content.Alpha(stateHover).Over(container)
	case e.FocusVisible():
		return content.Alpha(stateFocus).Over(container)
	}
	return container
}

// elevation gives an element the shadows of an M3 elevation level, 0 to 5:
// a key shadow and an ambient one, as M3's tokens draw them.
func elevation(e ui.Element, level int) ui.Element {
	k := ui.RGBA(0, 0, 0, 0.30)
	a := ui.RGBA(0, 0, 0, 0.15)
	switch level {
	case 1:
		e.Shadow(0, 1, 2, 0, k).Shadow(0, 1, 3, 1, a)
	case 2:
		e.Shadow(0, 1, 2, 0, k).Shadow(0, 2, 6, 2, a)
	case 3:
		e.Shadow(0, 1, 3, 0, k).Shadow(0, 4, 8, 3, a)
	case 4:
		e.Shadow(0, 2, 3, 0, k).Shadow(0, 6, 10, 4, a)
	case 5:
		e.Shadow(0, 4, 4, 0, k).Shadow(0, 8, 12, 6, a)
	}
	return e
}

// The shape scale, corner radii in dp.
const (
	shapeXS   = 4
	shapeS    = 8
	shapeM    = 12
	shapeL    = 16
	shapePane = 18 // refined desktop container corner radius (clears scrollbars cleanly)
	shapeXL   = 28
	shapeFull = 999
)

// Unified Google Material Design 3 motion tokens.
// Every coordinated layout change (sidebar, side sheet, Now Playing, route
// transitions) shares one clean M3 standard curve and duration so sibling
// elements always start, move and land on the exact same frame.
var (
	easeStandard = ui.CubicBezier(0.2, 0, 0, 1) // M3 standard easing (fast start, smooth settle)
	durFast      = 150 * time.Millisecond       // hover, focus, subtle fades
	durNav       = 200 * time.Millisecond       // crisp page transitions & hero cover flights
	durPanel     = 260 * time.Millisecond       // sidebar, side sheet, Now Playing & morphs
	durSlow      = 380 * time.Millisecond       // theme switches & cover color blends

	motionFast   = ui.Animation{Duration: durFast, Ease: easeStandard}
	motionFade   = ui.Animation{Duration: durFast, Ease: easeStandard, NonMotion: true}
	motionNav    = ui.Animation{Duration: durNav, Ease: easeStandard}
	motionPanel  = ui.Animation{Duration: durPanel, Ease: easeStandard}
	motionEffect = ui.Animation{Duration: durPanel, Ease: easeStandard, NonMotion: true}
	motionColor  = ui.Animation{Duration: durSlow, Ease: easeStandard, Oklab: true, NonMotion: true}
	motionLyrics = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0}}

	colorTransition = ui.ElementTransition{Duration: durFast, Ease: easeStandard, Colors: true}
	fadeTransition  = ui.ElementTransition{
		Duration: durPanel, Ease: easeStandard,
		Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0},
	}
)

// typeStyle is a role of the M3 type scale.
type typeStyle struct {
	size   float32
	weight int
	line   float32 // line height in dp
	track  float32 // letter spacing in dp
}

var (
	displaySmall   = typeStyle{36, 400, 44, 0}
	headlineLarge  = typeStyle{32, 400, 40, 0}
	headlineMedium = typeStyle{28, 400, 36, 0}
	headlineSmall  = typeStyle{24, 400, 32, 0}
	titleLarge     = typeStyle{22, 400, 28, 0}
	titleMedium    = typeStyle{16, 500, 24, 0.15}
	titleSmall     = typeStyle{14, 500, 20, 0.1}
	bodyLarge      = typeStyle{16, 400, 24, 0.5}
	bodyMedium     = typeStyle{14, 400, 20, 0.25}
	bodySmall      = typeStyle{12, 400, 16, 0.4}
	labelLarge     = typeStyle{14, 500, 20, 0.1}
	labelMedium    = typeStyle{12, 500, 16, 0.5}
	labelSmall     = typeStyle{11, 500, 16, 0.5}
)

// text shows s in a role of the type scale.
func text(c *ui.Context, s string, ts typeStyle, color ui.Color) ui.Element {
	return ui.Text(c, s).FontSize(ts.size).FontWeight(ts.weight).LineHeight(ts.line / ts.size).
		LetterSpacing(ts.track).TextColor(color)
}

// ---- components ---------------------------------------------------------

// iconButton is an M3 standard icon button: a 24dp icon in a 40dp circle
// with a state layer.
func iconButton(c *ui.Context, s *scheme, icon *ui.SVG, label string) ui.Element {
	b := ui.ButtonBase(c).Size(40, 40).Radius(shapeFull).Label(label).Tooltip(label).FocusRing(false).
		Justify(ui.Center).AlignItems(ui.Center).TextColor(s.OnSurfaceVariant).
		Transition(colorTransition)
	if b.IsDisabled() {
		b.TextColor(s.OnSurface.Alpha(0.38))
	} else {
		b.Background(layer(b, s.OnSurfaceVariant.Alpha(0), s.OnSurfaceVariant))
	}
	b.Children(func() { ui.Icon(c, icon).Size(24, 24) })
	return b
}

// toggleIconButton is an icon button that shows when it is on, with the
// selected colors of M3's toggle icon button.
func toggleIconButton(c *ui.Context, s *scheme, icon *ui.SVG, label string, on bool) ui.Element {
	b := iconButton(c, s, icon, label)
	if on {
		// Tinted, not filled: an on toggle shows no ring behind it.
		b.TextColor(s.Primary).Background(layer(b, s.Primary.Alpha(0), s.Primary))
	}
	return b
}

// filledButton is an M3 filled button: 40dp high, full corners, with an
// optional leading icon.
func filledButton(c *ui.Context, s *scheme, icon *ui.SVG, label string) ui.Element {
	return button(c, s, icon, label, s.Primary, s.OnPrimary, 0, 1)
}

// tonalButton is an M3 filled tonal button.
func tonalButton(c *ui.Context, s *scheme, icon *ui.SVG, label string) ui.Element {
	return button(c, s, icon, label, s.SecondaryContainer, s.OnSecondaryContainer, 0, 0)
}

// outlinedButton is an M3 outlined button.
func outlinedButton(c *ui.Context, s *scheme, icon *ui.SVG, label string) ui.Element {
	b := button(c, s, icon, label, s.Primary.Alpha(0), s.Primary, 0, 0)
	return b.Border(1, s.Outline)
}

func button(c *ui.Context, s *scheme, icon *ui.SVG, label string, container, content ui.Color, _ int, hoverLift int) ui.Element {
	b := ui.ButtonBase(c).Height(40).Radius(shapeFull).Gap(8).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).FocusRing(false).
		Transition(ui.ElementTransition{Duration: durFast, Ease: easeStandard, Colors: true, Shadows: true})
	if icon != nil {
		b.Padding(0, 24, 0, 16)
	} else {
		b.PaddingX(24)
	}
	if b.IsDisabled() {
		b.Background(s.OnSurface.Alpha(0.12)).TextColor(s.OnSurface.Alpha(0.38))
	} else {
		b.Background(layer(b, container, content)).TextColor(content)
		if hoverLift > 0 && b.Hovered() {
			elevation(b, 1)
		}
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(18, 18)
		}
		ui.Text(c, label).FontSize(labelLarge.size).FontWeight(labelLarge.weight).LetterSpacing(labelLarge.track).SingleLine()
	})
	return b
}

// m3Slider is a refined desktop slider: a slim pill track that thickens
// smoothly under the pointer, paired with a proportional thumb:
//   - size <= 12 (seek bar): whisper-quiet line at rest, blooming a 13dp thumb on hover/drag
//   - size 13..16 (volume): subtle 8dp dot at rest, 13dp on hover/drag
//   - size >= 18 (EQ preamp): always-visible 16dp thumb, 18dp on hover/drag
//
// m3VSlider is m3Slider standing up, lo at the bottom: the volume, opening
// above its button.
func m3VSlider(c *ui.Context, s *scheme, value *float64, lo, hi float64, label string) ui.Element {
	sl := ui.SliderBase(c, value, lo, hi).Vertical().Width(28).PaddingY(8).Label(label).FocusRing(false)
	frac := float32(0)
	if hi > lo {
		frac = float32((*value - lo) / (hi - lo))
	}
	frac = max(0, min(frac, 1))
	active := sl.Hovered() || sl.Pressed() || sl.Dragging()
	halo := sl.AnimateTo("halo", b2f(active), motionFade)
	knob := sl.AnimateTo("knob", pick(active, float32(13), 8), motionFast)
	trackW := sl.AnimateTo("tw", pick(active, float32(5.5), 4), motionFast)
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		x := r.X + r.W/2
		y0, y1 := r.Y+r.H, r.Y
		at := y0 - (y0-y1)*frac
		rad := trackW / 2
		p.Fill(ui.Rect{X: x - rad, Y: y1, W: trackW, H: y0 - y1}, s.OnSurface.Alpha(0.14), rad)
		if at < y0 {
			p.Fill(ui.Rect{X: x - rad, Y: at, W: trackW, H: max(y0-at, trackW)}, s.Primary, rad)
		}
		if halo > 0.01 {
			hr := (13.0/2 + 6) * halo
			p.Fill(ui.Rect{X: x - hr, Y: at - hr, W: 2 * hr, H: 2 * hr}, s.Primary.Alpha(0.14*halo), hr)
		}
		kr := knob / 2
		p.Fill(ui.Rect{X: x - kr, Y: at - kr, W: knob, H: knob}, s.Primary, kr)
	})
	return sl
}

func m3Slider(c *ui.Context, s *scheme, value *float64, lo, hi float64, label string, size float32) ui.Element {
	h := float32(22)
	if size >= 18 {
		h = 28
	}
	sl := ui.SliderBase(c, value, lo, hi).Height(h).PaddingX(8).Label(label).FocusRing(false)
	frac := float32(0)
	if hi > lo {
		frac = float32((*value - lo) / (hi - lo))
	}
	frac = max(0, min(frac, 1))
	active := sl.Hovered() || sl.Pressed() || sl.Dragging()
	disabled := sl.IsDisabled()

	restKnob, activeKnob := float32(0), float32(13)
	restTrack, activeTrack := float32(4), float32(6)
	switch {
	case size >= 18:
		restKnob, activeKnob = 16, 18
		restTrack, activeTrack = 4, 5
	case size > 12:
		restKnob, activeKnob = 8, 13
		restTrack, activeTrack = 4, 5.5
	}
	if disabled {
		active = false
	}
	halo := sl.AnimateTo("halo", b2f(active), motionFade)
	knob := sl.AnimateTo("knob", map[bool]float32{true: activeKnob, false: restKnob}[active], motionFast)
	trackH := sl.AnimateTo("th", map[bool]float32{true: activeTrack, false: restTrack}[active], motionFast)

	trackOn := s.Primary
	trackOff := s.OnSurface.Alpha(0.14)
	handle := s.Primary
	ring := s.OnPrimary
	if disabled {
		trackOn, trackOff, handle = s.OnSurface.Alpha(0.30), s.OnSurface.Alpha(0.10), s.OnSurface.Alpha(0.38)
	}
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		y := r.Y + r.H/2
		x0, x1 := r.X, r.X+r.W
		at := x0 + (x1-x0)*frac
		rad := trackH / 2
		p.Fill(ui.Rect{X: x0, Y: y - rad, W: x1 - x0, H: trackH}, trackOff, rad)
		if at > x0 {
			p.Fill(ui.Rect{X: x0, Y: y - rad, W: max(at-x0, trackH), H: trackH}, trackOn, rad)
		}
		if halo > 0.01 && !disabled {
			hr := (activeKnob/2 + 6) * halo
			p.Fill(ui.Rect{X: at - hr, Y: y - hr, W: 2 * hr, H: 2 * hr}, s.Primary.Alpha(0.14*halo), hr)
		}
		if knob > 0.5 {
			p.Fill(ui.Rect{X: at - knob/2, Y: y - knob/2, W: knob, H: knob}, handle, knob/2)
			if knob >= 11 && !disabled {
				// Subtle crisp inner highlight dot for tactile depth.
				inner := knob * 0.36
				p.Fill(ui.Rect{X: at - inner/2, Y: y - inner/2, W: inner, H: inner}, ring.Alpha(0.85), inner/2)
			}
		}
	})
	return sl
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// m3Switch is an M3 switch: a 52x32 track, outlined while off, and a
// handle that grows from 16dp to 24dp as it slides over, 28dp pressed.
func m3Switch(c *ui.Context, s *scheme, on *bool, label string) ui.Element {
	sw := ui.SwitchBase(c, on).Size(52, 32).Label(label).FocusRing(false).Cursor(ui.CursorPointer)
	k := sw.AnimateTo("on", b2f(*on), motionPanel)
	hovered, pressed := sw.Hovered(), sw.Pressed()
	haloAlpha := sw.AnimateTo("halo", b2f(hovered || pressed), motionFade)
	size := sw.AnimateTo("size", map[bool]float32{true: 28, false: 16 + 8*b2f(*on)}[pressed], motionFast)
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, s.ContainerHighest.MixOklab(s.Primary, k), 16)
		if k < 1 {
			p.Stroke(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, s.Outline.Alpha(1-k), 15, 2)
		}
		cx, cy := r.X+16+20*k, r.Y+16
		if haloAlpha > 0.01 {
			halo := s.OnSurface.MixOklab(s.Primary, k).Alpha(stateHover * haloAlpha)
			p.Fill(ui.Rect{X: cx - 20, Y: cy - 20, W: 40, H: 40}, halo, 20)
		}
		p.Fill(ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}, s.Outline.MixOklab(s.OnPrimary, k), size/2)
		if k > 0.5 {
			p.Icon(iconCheck, ui.Rect{X: cx - 8, Y: cy - 8, W: 16, H: 16}, s.OnPrimaryContainer.Alpha((k-0.5)*2))
		}
	})
	return sw
}

// filterChip is an M3 filter chip: 32dp high, 8dp corners, outlined while
// off, and in the secondary container with a check while on.
func filterChip(c *ui.Context, s *scheme, label string, on bool) ui.Element {
	ch := ui.ButtonBase(c).Height(32).Radius(shapeS).Gap(8).AlignItems(ui.Center).Label(label).FocusRing(false).
		Transition(colorTransition)
	if on {
		ch.Padding(0, 16, 0, 8).Background(layer(ch, s.SecondaryContainer, s.OnSecondaryContainer)).TextColor(s.OnSecondaryContainer)
	} else {
		ch.PaddingX(16).Border(1, s.OutlineVariant).Background(layer(ch, s.Surface.Alpha(0), s.OnSurfaceVariant)).TextColor(s.OnSurfaceVariant)
	}
	ch.Children(func() {
		if on {
			ui.Icon(c, iconCheck).Size(18, 18)
		}
		ui.Text(c, label).FontSize(labelLarge.size).FontWeight(labelLarge.weight).LetterSpacing(labelLarge.track).SingleLine()
	})
	return ch
}

// option is one choice of a dropdown: the value it sets and what it shows.
type option struct{ id, label string }

// dropdown is an M3 outlined exposed dropdown menu: a field showing the
// choice and a chevron, which opens a menu of the options below it, the
// current one checked. It returns the option chosen and whether it changed.
func dropdown(c *ui.Context, s *scheme, selected string, opts []option, label string) (string, bool) {
	cur := selected
	sel := ui.SelectBase(c, &cur)
	open := sel.Open()
	t := sel.Trigger.Height(40).Width(220).PaddingX(16).Gap(8).Radius(shapeS).AlignItems(ui.Center).
		Label(label).FocusRing(false).Cursor(ui.CursorPointer).Transition(colorTransition)
	if open {
		t.Border(2, s.Primary)
	} else {
		t.Border(1, s.Outline)
	}
	t.Background(layer(t, s.Surface.Alpha(0), s.OnSurface))
	shown := selected
	for _, o := range opts {
		if o.id == selected {
			shown = o.label
		}
	}
	t.Children(func() {
		text(c, shown, bodyLarge, s.OnSurface).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		r := t.AnimateTo("chevron", b2f(open)*180, motionFast)
		ui.Icon(c, iconExpandMore).Size(22, 22).TextColor(s.OnSurfaceVariant).Rotate(r)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Width(220).PaddingY(6).Radius(shapeS).Clip().Background(s.ContainerHigh)
		elevation(panel, 2)
		for _, o := range opts {
			on := o.id == selected
			item := sel.Item(o.id).Height(44).PaddingX(12).Gap(12).AlignItems(ui.Center)
			switch {
			case item.Highlighted():
				item.Background(s.OnSurface.Alpha(0.08))
			case on:
				item.Background(s.SecondaryContainer)
			}
			item.Children(func() {
				ui.Box(c).Size(20, 20).Center().Children(func() {
					if on {
						ui.Icon(c, iconCheck).Size(20, 20).TextColor(s.OnSurface)
					}
				})
				text(c, o.label, bodyLarge, s.OnSurface).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			})
		}
	})
	return cur, cur != selected
}

// navItem is an item of an M3 navigation drawer: a full-round active
// indicator in the secondary container behind the selected destination,
// whose icon fills.
func navItem(c *ui.Context, s *scheme, icon, iconOn *ui.SVG, label string, on bool) ui.Element {
	b := ui.ButtonBase(c).Height(44).FillWidth().Radius(shapeFull).Padding(0, 16, 0, 12).Gap(12).AlignItems(ui.Center).
		Label(label).FocusRing(false).Selected(on).
		Transition(colorTransition)
	if on {
		b.Background(layer(b, s.SecondaryContainer, s.OnSecondaryContainer)).TextColor(s.OnSecondaryContainer)
	} else {
		b.Background(layer(b, s.SecondaryContainer.Alpha(0), s.OnSurface)).TextColor(s.OnSurfaceVariant)
	}
	b.Children(func() {
		ic := icon
		if on && iconOn != nil {
			ic = iconOn
		}
		ui.Icon(c, ic).Size(24, 24)
		t := ui.Text(c, label).FontSize(labelLarge.size).FontWeight(labelLarge.weight).LetterSpacing(labelLarge.track).
			SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if on {
			t.FontWeight(600)
		}
	})
	return b
}

// textButton is an M3 text button, in the primary color.
func textButton(c *ui.Context, s *scheme, label string) ui.Element {
	b := ui.ButtonBase(c).Height(40).PaddingX(12).Radius(shapeFull).AlignItems(ui.Center).Label(label).FocusRing(false).
		TextColor(s.Primary).Transition(colorTransition)
	b.Background(layer(b, s.Primary.Alpha(0), s.Primary))
	b.Children(func() {
		ui.Text(c, label).FontSize(labelLarge.size).FontWeight(labelLarge.weight).LetterSpacing(labelLarge.track).SingleLine()
	})
	return b
}
