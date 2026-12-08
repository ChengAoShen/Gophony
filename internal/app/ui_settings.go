package app

import (
	"fmt"
	"gophony/internal/config"
	"gophony/internal/i18n"
	"gophony/internal/lastfm"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// The Settings page.

// ---- settings -------------------------------------------------------------

func (a *nativeApp) settingsPage(c *ui.Context, s *scheme) {
	st := settings.Get()
	change := func(fn func(*config.Settings)) {
		applySettings(settings.Change(fn))
	}
	ui.Scroll(c.Key("settings")).Grow(1).Margin(10, 3, 10, 0).Children(func() {
		ui.Column(c).MaxWidth(840).Padding(16, pagePad, barClear, pagePad).Gap(6).Children(func() {
			text(c, tr("settings.title"), headlineLarge, s.OnSurface).MarginBottom(4)

			settingsSection(c, s, tr("settings.account"), func() {
				settingsCard(c, s, func() {
					if a.loggedIn {
						// Who is signed in: the photo, name and handle of the
						// Google account, as YouTube Music's own menu shows.
						ui.Row(c).MinHeight(76).Padding(12, 24).Gap(16).AlignItems(ui.Center).Children(func() {
							avatar(c, s, a.account, 48)
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								name, sub := a.account.Name, a.account.Handle
								if name == "" {
									name = tr("settings.signed_in")
								}
								text(c, name, titleMedium, s.OnSurface).SingleLine().Ellipsis("…")
								if sub != "" {
									text(c, sub, bodyMedium, s.OnSurfaceVariant).SingleLine().Ellipsis("…")
								}
							})
							if outlinedButton(c, s, iconLogout, tr("settings.sign_out")).Clicked() {
								signOut()
							}
						})
						// An account with channels: the one used is chosen here.
						a.loadChannels()
						if len(a.channels) > 1 {
							ui.Box(c).Height(1).Background(s.OutlineVariant)
							ui.Row(c).MinHeight(60).Padding(10, 24).Gap(16).AlignItems(ui.Center).Children(func() {
								text(c, tr("settings.channel"), titleMedium, s.OnSurface).Grow(1)
								cur := ""
								opts := make([]option, 0, len(a.channels))
								for i, ch := range a.channels {
									id := fmt.Sprint(i)
									label := ch.Name
									if ch.Handle != "" {
										label += " · " + ch.Handle
									}
									if ch.Selected {
										cur = id
									}
									opts = append(opts, option{id, label})
								}
								if v, ok := dropdown(c.Key("channel"), s, cur, opts, tr("settings.channel")); ok {
									var i int
									if _, err := fmt.Sscan(v, &i); err == nil && i >= 0 && i < len(a.channels) {
										a.switchChannel(a.channels[i])
									}
								}
							})
						}
						// Off by default on YouTube Music: then what was liked in
						// YouTube's other apps is missing from Liked Songs.
						a.loadAccountSettings()
						if a.acct.Quality != 0 {
							ui.Box(c).Height(1).Background(s.OutlineVariant)
							settingSwitch(c, s, tr("settings.youtube_likes"), a.acct.YouTubeLikes, a.setYouTubeLikes)
						}
					} else {
						settingRow(c, s, tr("settings.not_signed_in"), func() {
							if filledButton(c, s, nil, tr("nav.signin")).Clicked() {
								signIn()
							}
						})
					}
				})
			})

			settingsSection(c, s, tr("settings.appearance"), func() {
				settingsCard(c, s, func() {
					ui.Row(c).MinHeight(60).Padding(10, 24).Gap(16).AlignItems(ui.Center).Children(func() {
						text(c, tr("settings.theme"), titleMedium, s.OnSurface).Grow(1)
						appearance := st.Appearance
						if appearance == "" {
							appearance = "system"
						}
						if v, ok := dropdown(c.Key("appearance"), s, appearance, []option{
							{"system", tr("settings.system")}, {"light", tr("settings.light")}, {"dark", tr("settings.dark")},
						}, tr("settings.theme")); ok {
							change(func(x *config.Settings) { x.Appearance = v })
						}
					})
					ui.Box(c).Height(1).Background(s.OutlineVariant)
					ui.Row(c).MinHeight(60).Padding(10, 24).Gap(16).AlignItems(ui.Center).Children(func() {
						text(c, tr("settings.language"), titleMedium, s.OnSurface).Grow(1)
						curLang := st.Language
						if curLang == "" {
							curLang = "auto"
						}
						opts := make([]option, 0, len(i18n.Languages))
						for _, l := range i18n.Languages {
							label := l.Name
							if l.ID == "auto" {
								label = tr("settings.lang_auto")
							}
							opts = append(opts, option{l.ID, label})
						}
						if v, ok := dropdown(c.Key("language"), s, curLang, opts, tr("settings.language")); ok {
							change(func(x *config.Settings) { x.Language = v })
						}
					})
				})
			})

			settingsSection(c, s, tr("settings.playback"), func() {
				settingsCard(c, s, func() {
					settingSwitch(c, s, tr("settings.close_to_tray"), st.CloseToTray, func(v bool) {
						change(func(x *config.Settings) { x.CloseToTray = v })
					})
					settingSwitch(c, s, tr("settings.notifications"), st.Notifications, func(v bool) {
						change(func(x *config.Settings) { x.Notifications = v })
					})
					settingSwitch(c, s, tr("settings.shortcuts"), st.GlobalShortcuts, func(v bool) {
						change(func(x *config.Settings) { x.GlobalShortcuts = v })
					})
					settingSwitch(c, s, tr("settings.tray_title"), st.TrayTitle, func(v bool) {
						change(func(x *config.Settings) { x.TrayTitle = v })
					})
					settingSwitch(c, s, tr("settings.mini_top"), st.MiniPlayerOnTop, func(v bool) {
						change(func(x *config.Settings) { x.MiniPlayerOnTop = v })
					})
					settingSwitch(c, s, tr("settings.discord"), st.Discord, func(v bool) {
						change(func(x *config.Settings) { x.Discord = v })
					})
				})
			})

			settingsSection(c, s, "Last.fm", func() {
				settingsCard(c, s, func() { a.lastfmSettings(c, s, st, change) })
			})

			settingsSection(c, s, tr("settings.sound"), func() {
				settingsCard(c, s, func() {
					settingRow(c, s, tr("player.equalizer"), func() {
						if tonalButton(c, s, iconTune, tr("settings.open")).Clicked() {
							a.sheet = "eq"
						}
					})
				})
			})

			// The stream is YouTube Music's own, at the quality it picks for
			// the account and connection; the app does not choose another.
			settingsSection(c, s, tr("settings.quality"), func() {
				settingsCard(c, s, func() {
					settingRow(c, s, tr("settings.quality_stream"), func() {
						// The account's own setting, as YouTube Music's web
						// player has it: signed out, YouTube picks.
						a.loadAccountSettings()
						if !a.loggedIn || a.acct.Quality == 0 {
							text(c, tr("settings.quality_auto"), bodyLarge, s.OnSurfaceVariant)
							return
						}
						if v, ok := dropdown(c.Key("quality"), s, fmt.Sprint(a.acct.Quality), []option{
							// YouTube's Normal is its default, what it streams
							// at unless told otherwise: Automatic, here.
							{"2", tr("quality.auto")}, {"1", tr("quality.low")}, {"3", tr("quality.high")},
						}, tr("settings.quality_stream")); ok {
							var q int
							fmt.Sscan(v, &q)
							a.setQuality(q)
						}
					})
				})
			})

			if proxySupported {
				settingsSection(c, s, tr("settings.network"), func() {
					settingsCard(c, s, func() { a.proxySettings(c, s, st, change) })
				})
			}

			settingsSection(c, s, tr("settings.about"), func() {
				settingsCard(c, s, func() {
					settingRow(c, s, appName+" "+appVersion, func() {
						updateSetting(c, s)
						if textButton(c, s, "GitHub").Clicked() {
							go mygo.Shell.OpenExternal(repoURL)
						}
					})
					if logPath != "" {
						ui.Box(c).Height(1).Background(s.OutlineVariant)
						settingRow(c, s, tr("settings.log"), func() {
							if textButton(c, s, tr("settings.log_copy")).Clicked() {
								_ = mygo.Clipboard.Write(transfer.TextData(logTail()))
							}
							if textButton(c, s, tr("settings.log_show")).Clicked() {
								go mygo.Shell.ShowItemInFolder(logPath)
							}
						})
					}
				})
			})
		})
	})
}

// lastfmSettings connects the Last.fm account, or shows it with the
// switch that scrobbles to it. Without an API account of the build's own,
// the user enters theirs first.
func (a *nativeApp) lastfmSettings(c *ui.Context, s *scheme, st config.Settings, change func(func(*config.Settings))) {
	switch {
	case st.LastfmSession != "":
		settingRow(c, s, trf("lastfm.connected", st.LastfmUser), func() {
			if textButton(c, s, tr("lastfm.disconnect")).Clicked() {
				scrobbler.Disconnect()
			}
		})
		ui.Box(c).Height(1).Background(s.OutlineVariant)
		settingSwitch(c, s, tr("lastfm.scrobble"), st.Lastfm, func(v bool) {
			change(func(x *config.Settings) { x.Lastfm = v })
		})
	case scrobbler.Connecting():
		settingRow(c, s, tr("lastfm.waiting"), func() {
			if textButton(c, s, tr("dialog.cancel")).Clicked() {
				scrobbler.Cancel()
			}
		})
	default:
		title := tr("lastfm.not_connected")
		if e := scrobbler.Err(); e != "" {
			title = e
		}
		own := !lastfm.BuiltIn()
		if own && !a.lfmFilled {
			a.lfmKey, a.lfmSecret, a.lfmFilled = st.LastfmKey, st.LastfmSecret, true
		}
		key, secret := strings.TrimSpace(a.lfmKey), strings.TrimSpace(a.lfmSecret)
		settingRow(c, s, title, func() {
			b := filledButton(c, s, nil, tr("lastfm.connect")).Disabled(own && (key == "" || secret == ""))
			if b.Clicked() {
				if own {
					change(func(x *config.Settings) { x.LastfmKey, x.LastfmSecret = key, secret })
				}
				scrobbler.Connect()
			}
		})
		if !own {
			return
		}
		ui.Column(c).Padding(0, 24, 16, 24).Gap(10).Children(func() {
			lastfmField(c, s, &a.lfmKey, tr("lastfm.api_key"), false)
			lastfmField(c, s, &a.lfmSecret, tr("lastfm.secret"), true)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				text(c, tr("lastfm.own_key"), bodyMedium, s.OnSurfaceVariant).Grow(1).MinWidth(0)
				if textButton(c, s, tr("lastfm.get_key")).Clicked() {
					go mygo.Shell.OpenExternal("https://www.last.fm/api/account/create")
				}
			})
		})
	}
}

// proxySettings is the proxy of the user's own, in place of the system's,
// which applies once the app starts again (proxy.go).
func (a *nativeApp) proxySettings(c *ui.Context, s *scheme, st config.Settings, change func(func(*config.Settings))) {
	if !a.proxyFilled {
		a.proxy, a.proxyFilled = st.Proxy, true
	}
	title := tr("settings.proxy")
	switch {
	case a.proxyInvalid:
		title = tr("settings.proxy_invalid")
	case st.Proxy != proxyInUse:
		title = tr("settings.proxy_restart")
	}
	settingRow(c, s, title, func() {
		if st.Proxy != proxyInUse && !a.proxyInvalid {
			if tonalButton(c, s, nil, tr("settings.restart")).Clicked() {
				settings.Flush()
				mygo.App.Relaunch()
			}
		}
	})
	ui.Column(c).Padding(0, 24, 16, 24).Gap(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				lastfmField(c, s, &a.proxy, "http://127.0.0.1:7890", false)
			})
			typed := strings.TrimSpace(a.proxy)
			if filledButton(c, s, nil, tr("settings.save")).Disabled(typed == st.Proxy).Clicked() {
				p, err := normalizeProxy(typed)
				a.proxyInvalid = err != nil
				if err == nil {
					a.proxy = p
					change(func(x *config.Settings) { x.Proxy = p })
				}
			}
		})
		text(c, tr("settings.proxy_hint"), bodyMedium, s.OnSurfaceVariant)
	})
}

// lastfmField is one line of the Last.fm API account.
func lastfmField(c *ui.Context, s *scheme, v *string, label string, secret bool) {
	ui.Row(c).Height(44).Padding(0, 14).Radius(shapeS).AlignItems(ui.Center).
		Border(1, s.Outline).Background(s.ContainerHighest).Children(func() {
		in := ui.TextInputBase(c, v).Grow(1).MinWidth(0).Placeholder(label).
			PlaceholderColor(s.OnSurfaceVariant).TextColor(s.OnSurface).FontSize(bodyLarge.size).Label(label)
		if secret {
			in.Password()
		}
	})
}

func settingsSection(c *ui.Context, s *scheme, title string, body func()) {
	text(c, title, titleSmall, s.Primary).Padding(16, 16, 6, 16)
	body()
}

// settingsCard groups settings in a card of the container color.
func settingsCard(c *ui.Context, s *scheme, body func()) {
	ui.Column(c).Radius(shapeXL).Background(s.Container).Clip().Children(body)
}

// settingRow is a setting's name, and its control at the end: no line of
// explanation under it, as each name says what it does.
func settingRow(c *ui.Context, s *scheme, title string, trailing func()) {
	ui.Row(c).MinHeight(56).Padding(8, 24).Gap(16).AlignItems(ui.Center).Children(func() {
		text(c, title, bodyLarge, s.OnSurface).Grow(1).MinWidth(0)
		if trailing != nil {
			trailing()
		}
	})
}

func settingSwitch(c *ui.Context, s *scheme, title string, on bool, set func(bool)) {
	v := on
	ui.Row(c).MinHeight(56).Padding(8, 24).Gap(16).AlignItems(ui.Center).Children(func() {
		text(c, title, bodyLarge, s.OnSurface).Grow(1).MinWidth(0)
		if m3Switch(c, s, &v, title).Changed() {
			set(v)
		}
	})
}
