package i18n

import (
	"strings"
	"testing"
)

func TestCatalogsComplete(t *testing.T) {
	ref := catalogs[Languages[0]]
	for _, lang := range Languages {
		c := catalogs[lang]
		for k := range ref {
			if _, ok := c[k]; !ok {
				t.Errorf("%s: missing key %q", lang, k)
			}
		}
		for k := range c {
			if _, ok := ref[k]; !ok {
				t.Errorf("%s: extra key %q", lang, k)
			}
		}
		// Placeholders must match so that the same arguments work.
		for k, v := range c {
			if strings.Count(v, "%") != strings.Count(ref[k], "%") {
				t.Errorf("%s: placeholders differ for %q", lang, k)
			}
		}
	}
}

func TestDuration(t *testing.T) {
	de, en := Get("de"), Get("en")
	cases := []struct {
		s      float64
		de, en string
	}{
		{0.5, "weniger als 1 Sekunde", "less than 1 second"},
		{1, "1 Sekunde", "1 second"},
		{90, "2 Minuten", "2 minutes"},
		{3 * 86400, "3 Tage", "3 days"},
		{365.25 * 86400 * 250, "250 Jahre", "250 years"},
		{365.25 * 86400 * 2.04e9, "2,0 × 10⁹ Jahre", "2.0 × 10⁹ years"},
		{365.25 * 86400 * 9.99e12, "1,0 × 10¹³ Jahre", "1.0 × 10¹³ years"},
	}
	for _, c := range cases {
		if got := de.Duration(c.s); got != c.de {
			t.Errorf("de %v: %q, want %q", c.s, got, c.de)
		}
		if got := en.Duration(c.s); got != c.en {
			t.Errorf("en %v: %q, want %q", c.s, got, c.en)
		}
	}
}
