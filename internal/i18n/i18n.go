// Package i18n holds Gophony's words in each of its languages, and picks
// the language: the one chosen in Settings, else the system's.
package i18n

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// Option is a language Settings offers: its code, and its name in itself.
type Option struct {
	ID, Name string
}

// Languages are the languages Settings offers, "auto" (the system's) first.
var Languages = []Option{
	{"auto", "Auto"},
	{"en", "English"},
	{"zh-CN", "简体中文"},
	{"zh-TW", "繁體中文"},
	{"ja", "日本語"},
	{"ko", "한국어"},
}

var systemLangOnce = sync.OnceValue(detectSystemLang)

func detectSystemLang() string {
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := normalizeLang(os.Getenv(env)); v != "" {
			return v
		}
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				line = strings.Trim(strings.TrimSpace(line), `",() `)
				if v := normalizeLang(line); v != "" {
					return v
				}
			}
		}
	}
	return "en"
}

func normalizeLang(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "c" || s == "posix" {
		return ""
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "_", "-")
	switch {
	case strings.HasPrefix(s, "zh-tw"), strings.HasPrefix(s, "zh-hk"), strings.HasPrefix(s, "zh-mo"), strings.HasPrefix(s, "zh-hant"):
		return "zh-TW"
	case strings.HasPrefix(s, "zh"):
		return "zh-CN"
	case strings.HasPrefix(s, "ja"):
		return "ja"
	case strings.HasPrefix(s, "ko"):
		return "ko"
	case strings.HasPrefix(s, "en"):
		return "en"
	}
	return ""
}

// Setting reports the language chosen in Settings: a code, or "" or
// "auto" for the system's. The app sets it as it starts.
var Setting func() string

// Current returns the active language code ("en", "zh-CN", "zh-TW", "ja", "ko").
func Current() string {
	if Setting != nil {
		if l := Setting(); l != "" && l != "auto" {
			return l
		}
	}
	return systemLangOnce()
}

// T returns the localized string for key in the active language, falling back
// to English if a translation is missing.
func T(key string) string {
	lang := Current()
	if tbl, ok := translations[lang]; ok {
		if v, ok := tbl[key]; ok {
			return v
		}
	}
	if v, ok := translations["en"][key]; ok {
		return v
	}
	return key
}

// Tf is T, with args put in its %s.
func Tf(key string, args ...any) string { return fmt.Sprintf(T(key), args...) }
