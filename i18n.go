package main

import "gophony/internal/i18n"

// tr and trf are the app's words in the language in use.
var (
	tr  = i18n.T
	trf = i18n.Tf
)

func init() {
	i18n.Setting = func() string {
		if settings == nil {
			return ""
		}
		return settings.Get().Language
	}
}
