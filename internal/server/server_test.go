package server

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/malte9202/passphrase/internal/generator"
	"github.com/malte9202/passphrase/internal/i18n"
	"github.com/malte9202/passphrase/wordlists"
)

func newTestServer(t *testing.T, cfg Config) http.Handler {
	t.Helper()
	lists, err := wordlists.All()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(lists, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func get(t *testing.T, h http.Handler, url string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func noLimit() Config { return Config{} }

func TestAPI(t *testing.T) {
	h := newTestServer(t, noLimit())
	rec := get(t, h, "/api/generate?lang=en&words=6&sep=dot&count=3&case=upper&digit=on")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var res apiResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Passphrases) != 3 {
		t.Fatalf("got %d passphrases", len(res.Passphrases))
	}
	for _, p := range res.Passphrases {
		if n := strings.Count(p, "."); n != 5 {
			t.Errorf("%q: %d separators, want 5", p, n)
		}
		if p != strings.ToUpper(p) {
			t.Errorf("%q not upper case", p)
		}
	}
	if res.ListSize != 7776 || res.Entropy < 80 || res.Strength != generator.StrengthVeryStrong || res.CrackTime <= 0 {
		t.Errorf("unexpected result %+v", res)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
}

func TestAPIMinLength(t *testing.T) {
	h := newTestServer(t, noLimit())
	rec := get(t, h, "/api/generate?words=4&minlen=40&count=20")
	var res apiResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	for _, p := range res.Passphrases {
		if utf8.RuneCountInString(p) < 40 {
			t.Errorf("%q shorter than 40", p)
		}
	}
	if res.Entropy >= 4*math.Log2(7776) {
		t.Errorf("entropy %v not reduced by minimum length", res.Entropy)
	}
}

func TestAPIBadRequest(t *testing.T) {
	h := newTestServer(t, noLimit())
	for _, q := range []string{"words=99", "words=abc", "lang=xx", "sep=foo", "count=0", "sep=custom&custom=toolong", "minlen=500", "words=3&minlen=128"} {
		rec := get(t, h, "/api/generate?"+q)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", q, rec.Code)
		}
		var e apiError
		if json.Unmarshal(rec.Body.Bytes(), &e); e.Error == "" {
			t.Errorf("%s: no error message", q)
		}
	}
}

func TestAPIErrorLanguage(t *testing.T) {
	h := newTestServer(t, noLimit())
	rec := get(t, h, "/api/generate?words=99", "Accept-Language", "en-US,en;q=0.9")
	if !strings.Contains(rec.Body.String(), "Number of words must be between 3 and 12") {
		t.Errorf("English error expected: %s", rec.Body)
	}
	rec = get(t, h, "/api/generate?words=99")
	if !strings.Contains(rec.Body.String(), "Anzahl Wörter muss zwischen 3 und 12") {
		t.Errorf("German error expected: %s", rec.Body)
	}
}

func TestAPIAvoidAmbiguous(t *testing.T) {
	h := newTestServer(t, noLimit())
	rec := get(t, h, "/api/generate?lang=de&case=title&sep=digit&digit=on&symbol=on&noamb=on&count=20")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var res apiResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.ListSize >= 7776 {
		t.Errorf("wordlist not filtered: %d", res.ListSize)
	}
	for _, p := range res.Passphrases {
		if strings.ContainsAny(p, "01|!I") {
			t.Errorf("%q contains ambiguous characters", p)
		}
	}
}

func TestIndexDoesNotGenerateByDefault(t *testing.T) {
	h := newTestServer(t, noLimit())
	rec := get(t, h, "/?words=6")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<li><code>") {
		t.Fatal("index generated passphrases without explicit submit")
	}
	if !strings.Contains(body, `id="bits">77.5<`) {
		t.Error("entropy not rendered")
	}
	if !strings.Contains(body, `<script type="application/json" id="config">{`) {
		t.Error("config JSON missing")
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("missing CSP header")
	}
}

func TestIndexServerGeneration(t *testing.T) {
	h := newTestServer(t, noLimit())
	body := get(t, h, "/?gen=1&count=4").Body.String()
	if n := strings.Count(body, "<li><code>"); n != 4 {
		t.Fatalf("got %d passphrases, want 4", n)
	}
	if !strings.Contains(body, i18n.Get("de").T("generated_server")) {
		t.Error("server generation notice missing")
	}
	if !strings.Contains(get(t, h, "/?noamb=on").Body.String(), `name="noamb" value="on" checked`) {
		t.Error("checkbox not rendered as checked")
	}
}

func TestIndexLanguage(t *testing.T) {
	h := newTestServer(t, noLimit())
	if body := get(t, h, "/?ui=en").Body.String(); !strings.Contains(body, `<html lang="en">`) || !strings.Contains(body, "Passphrase Generator") {
		t.Error("English UI not rendered")
	}
	if body := get(t, h, "/", "Accept-Language", "en-GB").Body.String(); !strings.Contains(body, `<html lang="en">`) {
		t.Error("Accept-Language ignored")
	}
	if body := get(t, h, "/", "Accept-Language", "fr-FR, de;q=0.5").Body.String(); !strings.Contains(body, `<html lang="de">`) {
		t.Error("fallback to German failed")
	}
}

func TestIndexEscapesInput(t *testing.T) {
	h := newTestServer(t, noLimit())
	rec := get(t, h, "/?sep=custom&custom=%3Cb%3E")
	if strings.Contains(rec.Body.String(), "<b>") {
		t.Fatal("custom separator not escaped")
	}
}

func TestWordlistEndpoint(t *testing.T) {
	h := newTestServer(t, noLimit())
	rec := get(t, h, "/wordlists/de.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var d struct{ Words []string }
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || len(d.Words) != 7776 {
		t.Fatalf("bad word list: %v, %d words", err, len(d.Words))
	}
	etag := rec.Header().Get("ETag")
	if rec := get(t, h, "/wordlists/de.json", "If-None-Match", etag); rec.Code != http.StatusNotModified {
		t.Errorf("conditional request: status %d", rec.Code)
	}
	for _, p := range []string{"/wordlists/xx.json", "/wordlists/de", "/wordlists/de.txt"} {
		if rec := get(t, h, p); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", p, rec.Code)
		}
	}
}

func TestRateLimit(t *testing.T) {
	h := newTestServer(t, Config{RateLimit: 0.001, RateBurst: 2})
	for i := range 2 {
		if rec := get(t, h, "/api/generate"); rec.Code != http.StatusOK {
			t.Fatalf("request %d: status %d", i, rec.Code)
		}
	}
	rec := get(t, h, "/api/generate")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := get(t, h, "/?gen=1"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("server-side page generation not limited: %d", rec.Code)
	}
	// Local generation (page without gen) and word lists are not limited.
	if rec := get(t, h, "/"); rec.Code != http.StatusOK {
		t.Errorf("page: status %d", rec.Code)
	}
	if rec := get(t, h, "/wordlists/en.json"); rec.Code != http.StatusOK {
		t.Errorf("word list: status %d", rec.Code)
	}
}

func TestClientIP(t *testing.T) {
	s := &Server{cfg: Config{TrustProxy: true}}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.7")
	if ip := s.clientIP(r); ip != "203.0.113.7" {
		t.Errorf("trusted proxy: %s", ip)
	}
	s.cfg.TrustProxy = false
	if ip := s.clientIP(r); ip != "10.0.0.1" {
		t.Errorf("untrusted: %s", ip)
	}
}

func TestHSTS(t *testing.T) {
	if get(t, newTestServer(t, noLimit()), "/").Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS sent over plain HTTP")
	}
	if get(t, newTestServer(t, Config{HSTS: true}), "/").Header().Get("Strict-Transport-Security") == "" {
		t.Error("HSTS missing with -hsts")
	}
}

func TestStaticAndNotFound(t *testing.T) {
	h := newTestServer(t, noLimit())
	for _, p := range []string{"/static/style.css", "/static/app.js", "/static/passgen.js"} {
		if rec := get(t, h, p); rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", p, rec.Code)
		}
	}
	if rec := get(t, h, "/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("/nope status %d", rec.Code)
	}
}

// jsOpts converts Go options to the JavaScript representation.
func jsOpts(o generator.Options) map[string]any {
	return map[string]any{
		"words": o.Words, "separator": o.Separator, "customSep": o.CustomSep,
		"case": o.Case, "appendDigit": o.AppendDigit, "appendSymbol": o.AppendSymbol,
		"avoidAmbiguous": o.AvoidAmbiguous, "minLength": o.MinLength, "count": o.Count,
	}
}

// TestJSParity checks that web/static/passgen.js behaves like the Go code.
func TestJSParity(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	lists, err := wordlists.All()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string][]string{}
	for _, l := range lists {
		byID[l.ID] = l.Words
	}

	type tc struct {
		lang string
		opts generator.Options
	}
	var cases []tc
	for _, lang := range []string{"de", "en"} {
		for _, cs := range []string{generator.CaseLower, generator.CaseTitle, generator.CaseUpper, generator.CaseRandom} {
			for _, sep := range []string{generator.SepDash, generator.SepNone, generator.SepDigit, generator.SepSymbol, generator.SepCustom} {
				for _, noamb := range []bool{false, true} {
					for _, minlen := range []int{0, 30, 60} {
						o := generator.Options{Words: 5, Separator: sep, CustomSep: "+*", Case: cs,
							AppendDigit: true, AppendSymbol: noamb, AvoidAmbiguous: noamb, MinLength: minlen, Count: 3}
						cases = append(cases, tc{lang, o})
					}
				}
			}
		}
	}
	// Invalid options.
	bad := []generator.Options{
		{Words: 2, Separator: "x", Case: "y", Count: 0, MinLength: -1},
		{Words: 13, Separator: generator.SepCustom, CustomSep: "l\n|x", Case: generator.CaseLower, Count: 21, AvoidAmbiguous: true, MinLength: 129},
		{Words: 3, Separator: generator.SepNone, Case: generator.CaseLower, Count: 1, MinLength: 100},
	}
	for _, o := range bad {
		cases = append(cases, tc{"en", o})
	}
	durations := []float64{0.2, 1, 59, 61, 3599, 7200, 86400 * 3, 86400 * 400, 3.15e10, 3.15e11, 9.99e14, 1e30}

	jsCases := make([]map[string]any, len(cases))
	for i, c := range cases {
		jsCases[i] = map[string]any{"lang": c.lang, "opts": jsOpts(c.opts)}
	}
	for _, ui := range i18n.Languages {
		cat := i18n.Get(ui)
		input, _ := json.Marshal(map[string]any{
			"cfg": newJSConfig(cat), "lists": byID, "cases": jsCases, "durations": durations,
		})
		cmd := exec.Command(node, "testdata/parity.js")
		cmd.Stdin = bytes.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("node: %v\n%s", err, stderr.String())
		}
		var res struct {
			Cases []struct {
				Codes    []string
				ListSize int
				Bits     float64
				Phrases  []string
			}
			Durations []string
		}
		if err := json.Unmarshal(out, &res); err != nil {
			t.Fatal(err)
		}
		for i, d := range durations {
			if want := cat.Duration(d); res.Durations[i] != want {
				t.Errorf("%s duration %v: js %q, go %q", ui, d, res.Durations[i], want)
			}
		}
		if ui != i18n.Languages[0] {
			continue // the remaining checks do not depend on the UI language
		}
		for i, c := range cases {
			got := res.Cases[i]
			gen := generator.New(byID[c.lang])
			a, err := gen.Analyze(c.opts)
			if codes := generator.Codes(err); strings.Join(codes, ",") != strings.Join(got.Codes, ",") {
				t.Errorf("case %d %+v: codes js %v, go %v", i, c.opts, got.Codes, codes)
				continue
			}
			if err != nil {
				continue
			}
			if got.ListSize != a.ListSize || math.Abs(got.Bits-a.Bits) > 1e-9 {
				t.Errorf("case %d %+v: js (%d, %v), go (%d, %v)", i, c.opts, got.ListSize, got.Bits, a.ListSize, a.Bits)
			}
			if len(got.Phrases) != c.opts.Count {
				t.Errorf("case %d: %d phrases", i, len(got.Phrases))
			}
			for _, p := range got.Phrases {
				if utf8.RuneCountInString(p) < c.opts.MinLength {
					t.Errorf("case %d: %q shorter than %d", i, p, c.opts.MinLength)
				}
				if c.opts.AvoidAmbiguous && (strings.ContainsAny(p, "01|!") || strings.Contains(p, "I") && strings.Contains(p, "l")) {
					t.Errorf("case %d: %q contains ambiguous characters", i, p)
				}
			}
		}
	}
}
