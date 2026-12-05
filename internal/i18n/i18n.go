// Package i18n holds the user interface translations (German and English).
// The same texts are passed to the JavaScript client as JSON.
package i18n

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// Languages lists the supported UI languages; the first one is the default.
var Languages = []string{"de", "en"}

// Catalog maps a message key to its text.
type Catalog map[string]string

var catalogs = map[string]Catalog{
	"de": {
		"title":                  "Passphrase-Generator",
		"lead":                   "Sichere, gut merkbare Passphrasen aus zufälligen Wörtern.",
		"other_lang":             "English",
		"wordlist":               "Wortliste",
		"words_unit":             "Wörter",
		"num_words":              "Anzahl Wörter",
		"separator":              "Trennzeichen",
		"sep_dash":               "Bindestrich ( - )",
		"sep_dot":                "Punkt ( . )",
		"sep_underscore":         "Unterstrich ( _ )",
		"sep_space":              "Leerzeichen",
		"sep_none":               "Keins",
		"sep_digit":              "Zufällige Ziffer",
		"sep_symbol":             "Zufälliges Sonderzeichen",
		"sep_custom":             "Eigenes …",
		"custom_sep":             "Eigenes Trennzeichen",
		"case":                   "Schreibweise",
		"case_lower":             "kleinbuchstaben",
		"case_title":             "Großer Anfangsbuchstabe",
		"case_upper":             "GROSSBUCHSTABEN",
		"case_random":            "Zufällig gemischt",
		"count":                  "Anzahl Passphrasen",
		"min_length":             "Mindestlänge (Zeichen, 0 = keine)",
		"append_digit":           "Ziffer anhängen",
		"append_symbol":          "Sonderzeichen anhängen",
		"avoid_ambiguous":        "Ähnlich aussehende Zeichen vermeiden",
		"generate":               "Neu generieren",
		"entropy":                "Entropie",
		"bits_per_phrase":        "Bit pro Passphrase",
		"words_usable":           "Wörter nutzbar",
		"crack_time":             "Durchschnittliche Zeit zum Erraten bei 10¹² Versuchen pro Sekunde",
		"copy":                   "Kopieren",
		"copied":                 "Kopiert ✓",
		"copy_failed":            "Fehler",
		"generated_local":        "Lokal in deinem Browser erzeugt. Die Passphrasen verlassen dein Gerät nicht.",
		"generated_server":       "Auf dem Server erzeugt, weil JavaScript deaktiviert ist. Für lokale Erzeugung JavaScript aktivieren.",
		"noscript":               "JavaScript ist deaktiviert. Mit „Neu generieren“ werden die Passphrasen auf dem Server erzeugt und übertragen.",
		"footer_privacy":         "Mit aktiviertem JavaScript werden Passphrasen ausschließlich in deinem Browser erzeugt (Web Crypto API). Der Server liefert nur die Seite und die Wortlisten aus.",
		"footer_api":             "Für Skripte gibt es eine serverseitige API:",
		"footer_lists":           "Wortlisten: dys2p (CC0) und EFF (CC BY 3.0 US).",
		"err_network":            "Wortliste konnte nicht geladen werden.",
		"err_rate":               "Zu viele Anfragen. Bitte kurz warten.",
		"err_internal":           "Interner Fehler.",
		"err_param":              "Ungültiger Wert für Parameter %s.",
		"err_words_range":        "Anzahl Wörter muss zwischen %d und %d liegen.",
		"err_count_range":        "Anzahl Passphrasen muss zwischen %d und %d liegen.",
		"err_minlen_range":       "Mindestlänge muss zwischen 0 und %d liegen.",
		"err_sep_unknown":        "Unbekanntes Trennzeichen.",
		"err_custom_too_long":    "Eigenes Trennzeichen darf höchstens %d Zeichen lang sein.",
		"err_custom_control":     "Eigenes Trennzeichen enthält Steuerzeichen.",
		"err_custom_ambiguous":   "Eigenes Trennzeichen enthält leicht verwechselbare Zeichen (%s).",
		"err_case_unknown":       "Unbekannte Schreibweise.",
		"err_no_words":           "Mit diesen Einstellungen bleiben keine Wörter übrig.",
		"err_minlen_unreachable": "Die Mindestlänge ist mit diesen Einstellungen kaum erreichbar. Mehr Wörter wählen oder die Mindestlänge senken.",
		"strength_weak":          "schwach",
		"strength_medium":        "mittel",
		"strength_strong":        "stark",
		"strength_very_strong":   "sehr stark",
		"time_instant":           "weniger als 1 Sekunde",
		"time_second":            "Sekunde",
		"time_seconds":           "Sekunden",
		"time_minute":            "Minute",
		"time_minutes":           "Minuten",
		"time_hour":              "Stunde",
		"time_hours":             "Stunden",
		"time_day":               "Tag",
		"time_days":              "Tage",
		"time_year":              "Jahr",
		"time_years":             "Jahre",
		"decimal":                ",",
	},
	"en": {
		"title":                  "Passphrase Generator",
		"lead":                   "Secure, memorable passphrases made of random words.",
		"other_lang":             "Deutsch",
		"wordlist":               "Word list",
		"words_unit":             "words",
		"num_words":              "Number of words",
		"separator":              "Separator",
		"sep_dash":               "Hyphen ( - )",
		"sep_dot":                "Dot ( . )",
		"sep_underscore":         "Underscore ( _ )",
		"sep_space":              "Space",
		"sep_none":               "None",
		"sep_digit":              "Random digit",
		"sep_symbol":             "Random symbol",
		"sep_custom":             "Custom …",
		"custom_sep":             "Custom separator",
		"case":                   "Capitalization",
		"case_lower":             "lowercase",
		"case_title":             "Capitalized",
		"case_upper":             "UPPERCASE",
		"case_random":            "Random mix",
		"count":                  "Number of passphrases",
		"min_length":             "Minimum length (characters, 0 = none)",
		"append_digit":           "Append a digit",
		"append_symbol":          "Append a symbol",
		"avoid_ambiguous":        "Avoid look-alike characters",
		"generate":               "Generate",
		"entropy":                "Entropy",
		"bits_per_phrase":        "bits per passphrase",
		"words_usable":           "usable words",
		"crack_time":             "Average time to guess at 10¹² guesses per second",
		"copy":                   "Copy",
		"copied":                 "Copied ✓",
		"copy_failed":            "Error",
		"generated_local":        "Generated locally in your browser. The passphrases never leave your device.",
		"generated_server":       "Generated on the server because JavaScript is disabled. Enable JavaScript for local generation.",
		"noscript":               "JavaScript is disabled. “Generate” will create the passphrases on the server and send them to you.",
		"footer_privacy":         "With JavaScript enabled, passphrases are generated only in your browser (Web Crypto API). The server just delivers the page and the word lists.",
		"footer_api":             "For scripts there is a server-side API:",
		"footer_lists":           "Word lists: dys2p (CC0) and EFF (CC BY 3.0 US).",
		"err_network":            "Could not load the word list.",
		"err_rate":               "Too many requests. Please wait a moment.",
		"err_internal":           "Internal error.",
		"err_param":              "Invalid value for parameter %s.",
		"err_words_range":        "Number of words must be between %d and %d.",
		"err_count_range":        "Number of passphrases must be between %d and %d.",
		"err_minlen_range":       "Minimum length must be between 0 and %d.",
		"err_sep_unknown":        "Unknown separator.",
		"err_custom_too_long":    "Custom separator may be at most %d characters long.",
		"err_custom_control":     "Custom separator contains control characters.",
		"err_custom_ambiguous":   "Custom separator contains look-alike characters (%s).",
		"err_case_unknown":       "Unknown capitalization.",
		"err_no_words":           "No words are left with these settings.",
		"err_minlen_unreachable": "The minimum length is hardly reachable with these settings. Choose more words or a lower minimum length.",
		"strength_weak":          "weak",
		"strength_medium":        "fair",
		"strength_strong":        "strong",
		"strength_very_strong":   "very strong",
		"time_instant":           "less than 1 second",
		"time_second":            "second",
		"time_seconds":           "seconds",
		"time_minute":            "minute",
		"time_minutes":           "minutes",
		"time_hour":              "hour",
		"time_hours":             "hours",
		"time_day":               "day",
		"time_days":              "days",
		"time_year":              "year",
		"time_years":             "years",
		"decimal":                ".",
	},
}

// Get returns the catalog for lang, falling back to the default language.
func Get(lang string) Catalog {
	if c, ok := catalogs[lang]; ok {
		return c
	}
	return catalogs[Languages[0]]
}

// T returns the text for key, formatted with args.
func (c Catalog) T(key string, args ...any) string {
	s, ok := c[key]
	if !ok {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// Detect picks the UI language from the "ui" query parameter or the
// Accept-Language header.
func Detect(r *http.Request) string {
	if l := r.URL.Query().Get("ui"); l != "" {
		if _, ok := catalogs[l]; ok {
			return l
		}
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		base := strings.ToLower(strings.SplitN(tag, "-", 2)[0])
		if _, ok := catalogs[base]; ok {
			return base
		}
	}
	return Languages[0]
}

// Duration formats a number of seconds as a rough, human readable time.
// web/static/passgen.js implements the same rules.
func (c Catalog) Duration(seconds float64) string {
	const (
		minute = 60
		hour   = 60 * minute
		day    = 24 * hour
		year   = 365.25 * day
	)
	unit := func(v float64, one, many string) string {
		n := math.Round(v)
		if n == 1 {
			return "1 " + c[one]
		}
		return strconv.FormatFloat(n, 'f', 0, 64) + " " + c[many]
	}
	switch {
	case seconds < 1:
		return c["time_instant"]
	case seconds < minute:
		return unit(seconds, "time_second", "time_seconds")
	case seconds < hour:
		return unit(seconds/minute, "time_minute", "time_minutes")
	case seconds < day:
		return unit(seconds/hour, "time_hour", "time_hours")
	case seconds < year:
		return unit(seconds/day, "time_day", "time_days")
	}
	years := seconds / year
	if years < 1e4 {
		return unit(years, "time_year", "time_years")
	}
	exp := int(math.Floor(math.Log10(years)))
	mant := math.Round(years/math.Pow(10, float64(exp))*10) / 10
	if mant >= 10 {
		exp++
		mant = math.Round(mant) / 10
	}
	m := strings.Replace(strconv.FormatFloat(mant, 'f', 1, 64), ".", c["decimal"], 1)
	return m + " × 10" + superscript(exp) + " " + c["time_years"]
}

func superscript(n int) string {
	const digits = "⁰¹²³⁴⁵⁶⁷⁸⁹"
	sup := []rune(digits)
	var b strings.Builder
	for _, r := range strconv.Itoa(n) {
		b.WriteRune(sup[r-'0'])
	}
	return b.String()
}
