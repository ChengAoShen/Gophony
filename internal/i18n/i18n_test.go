package i18n

import "testing"

func TestI18nCoverageAndNormalize(t *testing.T) {
	en := translations["en"]
	for _, lang := range []string{"zh-CN", "zh-TW", "ja", "ko"} {
		tbl := translations[lang]
		for k := range en {
			if tbl[k] == "" {
				t.Errorf("missing %s translation for key %q", lang, k)
			}
		}
	}
	for in, want := range map[string]string{
		"zh_CN.UTF-8": "zh-CN",
		"zh-Hans-CN":  "zh-CN",
		"zh-Hant-TW":  "zh-TW",
		"zh_HK":       "zh-TW",
		"ja_JP.UTF-8": "ja",
		"ko-KR":       "ko",
		"en_US.UTF-8": "en",
		"C":           "",
	} {
		if got := normalizeLang(in); got != want {
			t.Errorf("normalizeLang(%q) = %q, want %q", in, got, want)
		}
	}
}
