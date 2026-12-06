package main

import (
	"gophony/internal/config"
	"log"
	"runtime"

	"github.com/egoist/mygo"
)

// appTray is the menu bar (macOS) or notification area icon, with the
// playing track and the controls in its menu. Its state lives on the main
// thread.
type appTray struct {
	tray *mygo.Tray
	p    *Player
	st   *config.Store
	last Snapshot
}

func newAppTray(p *Player, st *config.Store) *appTray {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "gophony",
		Icon:           trayIcon(),
		IconIsTemplate: runtime.GOOS == "darwin",
		ToolTip:        appName,
	})
	if err != nil {
		log.Println("tray:", err)
		return nil
	}
	t := &appTray{tray: tray, p: p, st: st}
	t.refresh(Snapshot{})
	p.OnChange(func(c Change) {
		if c.Prev.Key() == c.Cur.Key() && c.Prev.Playing == c.Cur.Playing && c.Prev.Like == c.Cur.Like {
			return
		}
		mygo.RunOnMain(func() { t.refresh(c.Cur) })
	})
	return t
}

func (t *appTray) refresh(s Snapshot) {
	t.last = s
	set := t.st.Get()
	item := func(label, accel string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: accel, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
	}
	toggle := func(label string, on bool, fn func(*config.Settings, bool)) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Type: mygo.MenuItemCheckbox, Checked: on,
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				applySettings(t.st.Change(func(s *config.Settings) { fn(s, it.Checked) }))
			}}
	}

	var items []*mygo.MenuItem
	if s.Title != "" {
		items = append(items,
			&mygo.MenuItem{Label: truncate(s.Title, 48), Subtitle: truncate(s.Artist, 48), Disabled: true},
			mygo.Separator(),
		)
	} else {
		items = append(items, &mygo.MenuItem{Label: tr("menu.nothing_playing"), Disabled: true}, mygo.Separator())
	}
	playLabel := tr("player.play")
	if s.Playing {
		playLabel = tr("player.pause")
	}
	likeLabel := tr("player.like")
	if s.Liked() {
		likeLabel = tr("player.remove_like")
	}
	has := s.Title != ""
	items = append(items,
		&mygo.MenuItem{Label: playLabel, Disabled: !has, Click: func(*mygo.MenuItem, *mygo.Window) { t.p.PlayPause() }},
		&mygo.MenuItem{Label: tr("player.next"), Disabled: !has, Click: func(*mygo.MenuItem, *mygo.Window) { t.p.Next() }},
		&mygo.MenuItem{Label: tr("player.previous"), Disabled: !has, Click: func(*mygo.MenuItem, *mygo.Window) { t.p.Previous() }},
		&mygo.MenuItem{Label: likeLabel, Disabled: !has, Click: func(*mygo.MenuItem, *mygo.Window) { t.p.ToggleLike() }},
		mygo.Separator(),
		item(tr("menu.show_app"), "", showMain),
		item(tr("player.mini_player"), "", toggleMini),
		item(tr("player.desktop_lyrics"), "", toggleDesktopLyrics),
		mygo.Separator(),
		&mygo.MenuItem{Label: tr("nav.settings"), Submenu: []*mygo.MenuItem{
			toggle(tr("settings.close_to_tray"), set.CloseToTray, func(s *config.Settings, on bool) { s.CloseToTray = on }),
			toggle(tr("settings.notifications"), set.Notifications, func(s *config.Settings, on bool) { s.Notifications = on }),
			toggle(tr("settings.shortcuts"), set.GlobalShortcuts, func(s *config.Settings, on bool) { s.GlobalShortcuts = on }),
			toggle(tr("settings.mini_top"), set.MiniPlayerOnTop, func(s *config.Settings, on bool) { s.MiniPlayerOnTop = on }),
			toggle(tr("settings.tray_title"), set.TrayTitle, func(s *config.Settings, on bool) { s.TrayTitle = on }),
		}},
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleQuit, Label: tr("menu.quit")},
	)
	if runtime.GOOS != "darwin" {
		// Only the macOS menu bar shows a title beside the icon.
		sub := items[len(items)-3].Submenu
		items[len(items)-3].Submenu = sub[:len(sub)-1]
	}
	t.tray.SetMenu(mygo.NewMenu(items))

	tip := appName
	if has {
		tip = s.Title + " — " + s.Artist
	}
	t.tray.SetToolTip(truncate(tip, 120))
	if runtime.GOOS == "darwin" {
		title := ""
		if set.TrayTitle && has {
			title = truncate(s.Title, 28)
			if !s.Playing {
				title = "❙❙ " + title
			}
		}
		t.tray.SetTitle(title)
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
