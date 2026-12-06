package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The popover above the player bar's dock: Up Next, or the equalizer.

// ---- floating utility popover (Up Next / Equalizer) -----------------------

// sideSheet renders Up Next / Equalizer as a compact floating popover anchored
// right above the bottom-right player dock, with no darkening scrim over the
// main workspace.
func (a *nativeApp) sideSheet(c *ui.Context, s *scheme, t float32) {
	closing := a.sheet == ""
	// Transparent click-outside catcher above the player bar (zero dimming).
	dismiss := ui.Box(c.Key("sheet-dismiss")).Absolute().Top(0).Left(0).Right(0).Bottom(playerBarHeight).
		IgnoreInput(closing)
	if dismiss.Clicked() {
		a.sheet = ""
	}

	which := a.sheet
	if which == "" {
		which = a.lastSheet
	}
	bg := s.paneColor()
	border := s.OutlineVariant.Alpha(0.55)
	if s.Dark {
		bg = s.Container
		border = s.OutlineVariant.Alpha(0.75)
	}
	sc := 0.94 + 0.06*t
	sheet := ui.Column(c.Key("sheet")).Absolute().Right(16+barGap).Bottom(playerBarHeight+8).
		Width(360).Height(480).MaxHeightPercent(74).
		Radius(shapePane).Background(bg).Border(1, border).Clip().
		TransformOrigin(0.85, 1.0).Scale(sc, sc).Translate(0, 14*(1-t)).Opacity(t).
		IgnoreInput(closing).AccessHidden(closing)
	if s.Dark {
		sheet.Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.48)).Shadow(0, 2, 10, 0, ui.RGBA(0, 0, 0, 0.28))
	} else {
		sheet.Shadow(0, 10, 28, 0, ui.RGBA(0, 0, 0, 0.12)).Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.06))
	}
	sheet.Children(func() {
		title := map[string]string{"queue": tr("player.up_next"), "eq": tr("player.equalizer")}[which]
		ui.Row(c).Height(52).Padding(0, 12, 0, 18).AlignItems(ui.Center).Children(func() {
			text(c, title, titleMedium, s.OnSurface).FontWeight(600).Grow(1)
			if which == "queue" && a.queueBusy {
				ui.Spinner(c).Size(16, 16).TextColor(s.Primary).MarginRight(6)
			}
			if dockIconButton(c, s, iconClose, tr("player.close"), false, 32, 18).Clicked() {
				a.sheet = ""
			}
		})
		ui.Box(c).Height(1).Background(s.OutlineVariant.Alpha(0.45))
		switch which {
		case "queue":
			a.queueList(c, s)
		case "eq":
			ui.Scroll(c).Grow(1).MinHeight(0).Margin(6, 3, 10, 0).Children(func() { equalizerPanel(c, s) })
		}
	})
}

func (a *nativeApp) queueList(c *ui.Context, s *scheme) {
	if len(a.queue) == 0 {
		text(c, tr("queue.empty"), bodyMedium, s.OnSurfaceVariant).Padding(16, 20)
		return
	}
	ui.List(c.Key("queue"), nil, len(a.queue), func(i int) {
		q := a.queue[i]
		if a.pending(q.VideoID, a.p.Snapshot()) {
			q.Selected = true
		}
		r := ui.Row(c).Margin(0, 10).Padding(6, 10).Gap(12).Height(58).Radius(shapeM).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Transition(colorTransition)
		if q.Selected {
			r.Background(layer(r, s.SecondaryContainer, s.OnSecondaryContainer))
		} else {
			r.Background(layer(r, s.OnSurface.Alpha(0), s.OnSurface))
		}
		r.Children(func() {
			netimage.Image(c, q.Thumb, netimage.Options{MaxSide: 88}).Size(44, 44).Radius(shapeS)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				col := s.OnSurface
				if q.Selected {
					col = s.OnSecondaryContainer
				}
				text(c, q.Title, bodyMedium, col).FontWeight(500).SingleLine().Ellipsis("…")
				text(c, q.Artist, bodySmall, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
			})
			text(c, q.Duration, labelSmall, s.OnSurfaceVariant).FontFeatures("tnum")
		})
		if r.Clicked() && q.Endpoint != "" {
			a.startPlaying(q.VideoID)
			a.play(q.Endpoint)
			go func() {
				time.Sleep(800 * time.Millisecond)
				a.win.Update(a.refreshQueue)
			}()
		}
	}).Grow(1).Margin(6, 3, 10, 0).PaddingBottom(6)
}
