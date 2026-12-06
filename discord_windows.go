//go:build windows

package main

import (
	"errors"
	"io"
	"os"
	"strconv"
)

// dialDiscord opens the named pipe of the Discord app, discord-ipc-0 to -9.
func dialDiscord() (io.ReadWriteCloser, error) {
	for i := range 10 {
		if f, err := os.OpenFile(`\\.\pipe\discord-ipc-`+strconv.Itoa(i), os.O_RDWR, 0); err == nil {
			return f, nil
		}
	}
	return nil, errors.New("discord: not running")
}
