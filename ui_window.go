package main

import (
	"github.com/egoist/mygo/ui"
)

// The main window, laid out as an M3 app on a large screen: a navigation
// drawer, a search bar over a content pane, an optional side sheet beside
// it, and the player across the bottom. Colors are roles of the scheme
// (ui_theme.go), sizes M3's 4dp grid, motion M3's easing and durations.

// newRouter makes the pages' router: pages fade through each other over
// M3's medium emphasized duration, and a cover flies from its card into
// the page it opens, as M3's container transform.
func newRouter() *ui.Router {
	r := ui.NewRouter("/home")
	r.Transition = ui.TransitionMatch
	r.Animation = &motionNav
	return r
}

// hero identifies a cover across pages, for the container transform.
type hero struct{ id string }

// windowColor and paneColor are the window's background, behind the
// drawer and the player, and the pane the pages sit in, as Google's M3
// apps on large screens lay them out.
func (s *scheme) windowColor() ui.Color {
	if s.Dark {
		return s.Surface
	}
	return s.ContainerLow
}

func (s *scheme) paneColor() ui.Color {
	if s.Dark {
		return s.ContainerLow
	}
	return s.ContainerLowest
}

// The player bar floats over the bottom of the content pane, one row tall,
// as Apple Music's does: barFloatH is its height, barGap its distance from
// the pane's edges, playerBarHeight the strip it covers at the bottom of
// the window (what Now Playing and the popovers keep clear of), and
// barClear the room a page leaves under its last row so that it can scroll
// out from under the bar.
const (
	barFloatH       = 64
	barGap          = 12
	playerBarHeight = 16 + barGap + barFloatH
	barClear        = barFloatH + 2*barGap + 8
)

// titleBarHeight returns the unified top bar height aligned dead-center with
// the macOS traffic lights (56pt on macOS when TrafficLightPosition.Y == 20).
func titleBarHeight(c *ui.Context) float32 {
	return max(c.TitleBar().Height, 56)
}

func (a *nativeApp) view(c *ui.Context) {
	// The cover first, so that every part of this frame (bar, Now Playing,
	// backdrop) shows the same one.
	a.syncCover(a.p.Snapshot())
	if loc := a.router.Location(); loc != a.shownLoc {
		a.shownLoc = loc
		a.entered(loc)
	}
	root := ui.Box(c).Fill()
	s := m3(c, root)
	root.Background(s.windowColor())

	playbackKeys(c, root, a.playPause, a.p)
	if !a.nowPlaying {
		c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.search.Focus() })
		c.OnShortcut(ui.Cmd, ui.KeyR, a.refreshCurrent)
		c.OnShortcut(ui.Cmd, ui.KeyBackslash, func() { a.sidebarCollapsed = !a.sidebarCollapsed })
		c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.router.Back)
		c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.router.Forward)
	}
	// Escape closes the popover first, over Now Playing too.
	if a.sheet != "" {
		c.OnShortcut(0, ui.KeyEscape, func() { a.sheet = "" })
	}

	if a.sheet != "" {
		a.lastSheet = a.sheet
	}

	// Single synchronized scalar drivers: every coordinated layout change
	// (drawer/topBar/pane, popover, backdrop/nowPlaying/playerBar)
	// moves on the exact same clock and curve so nothing separates.
	sideT := root.AnimateTo("sidebar", b2f(!a.sidebarCollapsed), motionPanel)
	sheetT := root.AnimateTo("sheet", b2f(a.sheet != ""), motionNav)
	npT := root.AnimateTo("np", b2f(a.nowPlaying), motionPanel)

	bar := c.TitleBar()
	barH := titleBarHeight(c)
	// Unified top-bar left rail: traffic lights sit at 20..72pt on macOS,
	// followed by fixed Sidebar Toggle + Back/Forward/Refresh up to X=248,
	// where both the Search Bar and expanded Content Pane start cleanly.
	const sidebarW = float32(248)
	controlsX := float32(20)
	if bar.Left > 0 {
		controlsX = bar.Left + 14
	}

	barScheme := s
	var ns *scheme
	if npT > 0.001 {
		ns = a.nowPlayingView(c, root)
		barScheme = mixScheme(s, ns, npT)
	}

	root.Children(func() {
		// Layer 0: Main workspace above the shared bottom player bar.
		// The sidebar runs the window's full height, with Settings at its
		// foot; the player bar floats over the content pane, not under it.
		ui.Column(c.Key("workspace")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			IgnoreInput(a.nowPlaying).AccessHidden(a.nowPlaying).Children(func() {
			// Full-width unified title/toolbar: stays rock-solid when toggling
			// the sidebar or navigating pages — zero horizontal drift or jump.
			a.topBar(c, s, barH, controlsX, sidebarW)

			// Below the toolbar: rigid sidebar drawer pushing the content pane
			// in exact 1:1 lockstep with sideT. Both siblings stay mounted with
			// stable keys so expanding never remounts the drawer or content tree.
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				a.drawer(c, s, sideT, sidebarW)
				padL := 16 * (1 - sideT)
				paneArea := ui.Box(c.Key("pane")).Grow(1).MinWidth(0).FillHeight().Clip()
				paneArea.Children(func() {
					ui.Box(c.Key("pane-content")).Fill().Padding(0, 16, 16, padL).Children(func() {
						ui.Column(c).Fill().Radius(shapePane).Background(s.paneColor()).Clip().
							Children(func() { a.content(c, s) })
					})
				})
			})
		})

		// Layer 1 & 2: Full-window Now Playing backdrop + upper stage.
		if npT > 0.001 {
			ui.Box(c.Key("np-backdrop")).Absolute().Fill().Opacity(npT).IgnoreInput(true).Children(func() {
				a.backdrop(c, ns)
			})
			ui.Column(c.Key("np-body")).Absolute().Top(0).Left(0).Right(0).Bottom(playerBarHeight).
				Opacity(npT).Translate(0, 20*(1-npT)).
				IgnoreInput(!a.nowPlaying).AccessHidden(!a.nowPlaying).Children(func() {
				a.nowPlayingBody(c, ns)
			})
		}

		// Compact floating popover (Up Next / Equalizer) above the
		// bottom-right dock, over Now Playing as well, in the colors of
		// what it floats over; no dark scrim.
		if sheetT > 0.001 && a.lastSheet != "" {
			a.sideSheet(c, barScheme, sheetT)
		}

		// Layer 3: the one player bar, floating inside the content pane's
		// bottom edge, and widening to the window's when Now Playing opens,
		// on the same clocks as the sidebar and Now Playing.
		paneL := sidebarW*sideT + 16*(1-sideT)
		mix := func(from, to float32) float32 { return from + (to-from)*npT }
		ui.Box(c.Key("player-bar")).Absolute().Left(mix(paneL+barGap, 16)).Right(mix(16+barGap, 16)).
			Bottom(mix(16+barGap, 16)).Height(barFloatH).Children(func() {
			a.playerBar(c, barScheme)
		})
		a.noticeView(c, barScheme, root, mix(16+barGap, 16)+barFloatH+12)
		a.newPlaylistDialog(c, s)
	})
}
