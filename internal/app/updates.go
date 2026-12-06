package app

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Gophony updates itself from its GitHub releases, which the release
// workflow signs: a while after launch and then once a day it checks, and
// a new version shows as a card at the foot of the drawer, in Settings ›
// About, where the user can also check, and in the app menu on macOS. The
// update downloads in the background and runs once the app restarts.
// Builds that cannot update themselves (development builds, and packages
// a package manager installed) show none of it.

// updateStage is where an update is.
type updateStage int

const (
	updateIdle        updateStage = iota
	updateChecking                // asked the user's way
	updateLatest                  // the user checked: nothing newer
	updateAvailable               // a newer version, not downloaded
	updateDownloading             // downloading it; updates.progress tells how far
	updateReady                   // installed: it runs after a restart
	updateFailed                  // the check or the download failed
)

// updates is the state of updating, on the main thread only.
var updates struct {
	stage    updateStage
	found    *mygo.Update
	progress float64 // 0…1 while downloading
}

// updatesEnabled reports whether this build can update itself.
func updatesEnabled() bool { return mygo.Updater.Enabled() }

// startUpdates checks for updates a while after launch, then once a day.
func startUpdates() {
	if !updatesEnabled() {
		return
	}
	go func() {
		time.Sleep(10 * time.Second)
		for {
			checkForUpdates(false)
			time.Sleep(24 * time.Hour)
		}
	}()
}

// updateRedraw shows the update's state anew.
func updateRedraw() {
	if mainWin != nil {
		mainWin.Invalidate()
	}
}

// checkForUpdates looks for a newer version; asked, it says when there is
// none or the check failed, as background checks do not.
func checkForUpdates(asked bool) {
	mygo.RunOnMain(func() {
		switch updates.stage {
		case updateChecking, updateDownloading, updateReady:
			return
		case updateAvailable:
			if !asked {
				return
			}
		}
		if asked {
			updates.stage = updateChecking
			updateRedraw()
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			up, err := mygo.Updater.Check(ctx)
			mygo.RunOnMain(func() {
				switch {
				case err != nil:
					log.Println("update: check:", err)
					if asked {
						updates.stage = updateFailed
					}
				case up != nil:
					updates.found, updates.stage = up, updateAvailable
				case asked:
					updates.stage = updateLatest
				}
				updateRedraw()
			})
		}()
	})
}

// installUpdate downloads the update found and installs it, to run after
// a restart.
func installUpdate() {
	up := updates.found
	if up == nil || updates.stage == updateDownloading || updates.stage == updateReady {
		return
	}
	updates.stage, updates.progress = updateDownloading, 0
	updateRedraw()
	go func() {
		last := time.Time{}
		err := up.Install(context.Background(), func(done, total int64) {
			if total <= 0 || time.Since(last) < 100*time.Millisecond {
				return
			}
			last = time.Now()
			p := float64(done) / float64(total)
			mygo.RunOnMain(func() {
				if updates.stage == updateDownloading {
					updates.progress = p
					updateRedraw()
				}
			})
		})
		mygo.RunOnMain(func() {
			if err != nil {
				log.Println("update: install:", err)
				updates.stage = updateFailed
			} else {
				updates.stage = updateReady
			}
			updateRedraw()
		})
	}()
}

// restartToUpdate restarts into the update installed.
func restartToUpdate() {
	quitting = true
	settings.Flush()
	mygo.App.Relaunch()
}

// updateCard is the card at the foot of the drawer while a new version is
// there to install.
func updateCard(c *ui.Context, s *scheme) {
	stage := updates.stage
	if updates.found == nil || stage != updateAvailable && stage != updateDownloading && stage != updateReady {
		return
	}
	ui.Column(c).Margin(0, 0, 8, 0).Padding(14, 16, 16, 16).Gap(10).Radius(shapeL).
		Background(s.SecondaryContainer).Children(func() {
		text(c, trf("update.available", updates.found.Version), titleSmall, s.OnSecondaryContainer).Wrap()
		switch stage {
		case updateAvailable:
			if filledButton(c, s, nil, tr("update.install")).FillWidth().Justify(ui.Center).Clicked() {
				installUpdate()
			}
		case updateDownloading:
			updateProgress(c, s)
		case updateReady:
			if filledButton(c, s, nil, tr("update.restart")).FillWidth().Justify(ui.Center).Clicked() {
				restartToUpdate()
			}
		}
	})
}

// updateProgress is how far the download got: a bar, and the share done.
func updateProgress(c *ui.Context, s *scheme) {
	ui.Column(c).Gap(6).Children(func() {
		text(c, trf("update.downloading", fmt.Sprintf("%d%%", int(updates.progress*100))), bodySmall, s.OnSecondaryContainer.Alpha(0.9))
		ui.Box(c).Height(4).Radius(shapeFull).Background(s.OnSecondaryContainer.Alpha(0.16)).Clip().Children(func() {
			ui.Box(c).Height(4).WidthPercent(float32(100 * updates.progress)).Radius(shapeFull).Background(s.Primary)
		})
	})
}

// updateSetting is the end of Settings › About's row: the way to check,
// and what came of it.
func updateSetting(c *ui.Context, s *scheme) {
	if !updatesEnabled() {
		return
	}
	switch updates.stage {
	case updateChecking:
		ui.Spinner(c).Size(18, 18).TextColor(s.Primary)
	case updateDownloading:
		text(c, trf("update.downloading", fmt.Sprintf("%d%%", int(updates.progress*100))), bodyMedium, s.OnSurfaceVariant)
	case updateAvailable:
		if tonalButton(c, s, nil, trf("update.install_version", updates.found.Version)).Clicked() {
			installUpdate()
		}
	case updateReady:
		if tonalButton(c, s, nil, tr("update.restart")).Clicked() {
			restartToUpdate()
		}
	default:
		if updates.stage == updateLatest {
			text(c, tr("update.latest"), bodyMedium, s.OnSurfaceVariant)
		} else if updates.stage == updateFailed {
			text(c, tr("update.failed"), bodyMedium, s.OnSurfaceVariant)
		}
		if textButton(c, s, tr("update.check")).Clicked() {
			checkForUpdates(true)
		}
	}
}
