package app

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The log is a file in the user-data folder that users send along with a
// bug report: errors of the app and what the player page saw of playback.
// It holds no song titles, only video ids, and not the proxy's address.
const (
	logName     = "gophony.log"
	logMaxBytes = 1 << 20
	logCopyMax  = 64 << 10 // what Copy log puts on the clipboard: its tail
)

var logPath string

// initLog sends the standard logger to stderr and to the log file, keeping
// the previous run's as gophony.log.old once it is large.
func initLog(dir string) {
	if dir == "" {
		return
	}
	p := filepath.Join(dir, logName)
	if fi, err := os.Stat(p); err == nil && fi.Size() > logMaxBytes {
		_ = os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		log.Println("log file:", err)
		return
	}
	logPath = p
	log.SetOutput(io.MultiWriter(os.Stderr, f))
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.Printf("---- %s %s on %s/%s, started %s", appName, appVersion, runtime.GOOS, runtime.GOARCH, time.Now().Format(time.RFC3339))
}

// logTail is the end of the log file, from a whole line.
func logTail() string {
	if logPath == "" {
		return ""
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	if len(b) > logCopyMax {
		b = b[len(b)-logCopyMax:]
		if i := strings.IndexByte(string(b), '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	return string(b)
}

var pageLogMu sync.Mutex
var pageLogCount int
var pageLogMinute time.Time

// pageLog logs what the player page reports, at most 60 lines a minute so
// that a page in a loop cannot fill the disk.
func pageLog(msg string) {
	pageLogMu.Lock()
	if now := time.Now(); now.Sub(pageLogMinute) > time.Minute {
		pageLogMinute, pageLogCount = now, 0
	}
	pageLogCount++
	ok := pageLogCount <= 60
	pageLogMu.Unlock()
	if !ok {
		return
	}
	if len(msg) > 600 {
		msg = msg[:600]
	}
	log.Println(fmt.Sprint("page: ", msg))
}
