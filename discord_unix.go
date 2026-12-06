//go:build !windows

package main

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// dialDiscord opens the socket of the Discord app: discord-ipc-0 to -9 in
// the runtime or temporary folder, or in the Flatpak's or the Snap's.
func dialDiscord() (io.ReadWriteCloser, error) {
	var dirs []string
	for _, env := range []string{"XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"} {
		if d := os.Getenv(env); d != "" {
			dirs = append(dirs, d)
		}
	}
	dirs = append(dirs, os.TempDir(), "/tmp")
	for _, dir := range dirs {
		for _, sub := range []string{"", "app/com.discordapp.Discord", "snap.discord", ".flatpak/dev.vencord.Vesktop/xdg-run"} {
			for i := range 10 {
				path := filepath.Join(dir, sub, "discord-ipc-"+strconv.Itoa(i))
				if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
					return c, nil
				}
			}
		}
	}
	return nil, errors.New("discord: not running")
}
