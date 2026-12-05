package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"passphrase/wordlists"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	lists, err := wordlists.All()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(lists)
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func get(t *testing.T, h http.Handler, url string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	return rec
}

func TestAPI(t *testing.T) {
	h := newTestServer(t)
	rec := get(t, h, "/api/generate?lang=en&words=6&sep=dot&count=3&case=upper&digit=on")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var res result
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
	if res.ListSize != 7776 || res.Entropy < 80 {
		t.Errorf("unexpected list size %d / entropy %v", res.ListSize, res.Entropy)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
}

func TestAPIBadRequest(t *testing.T) {
	h := newTestServer(t)
	for _, q := range []string{"words=99", "words=abc", "lang=xx", "sep=foo", "count=0", "sep=custom&custom=toolong"} {
		if rec := get(t, h, "/api/generate?"+q); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", q, rec.Code)
		}
	}
}

func TestIndex(t *testing.T) {
	h := newTestServer(t)
	rec := get(t, h, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Passphrase-Generator") || strings.Count(body, "<li><code>") != 5 {
		t.Fatalf("unexpected body:\n%s", body)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("missing CSP header")
	}
}

func TestIndexEscapesInput(t *testing.T) {
	h := newTestServer(t)
	rec := get(t, h, "/?sep=custom&custom=%3Cb%3E")
	if strings.Contains(rec.Body.String(), "<b>") {
		t.Fatal("custom separator not escaped")
	}
}

func TestStaticAndNotFound(t *testing.T) {
	h := newTestServer(t)
	if rec := get(t, h, "/static/style.css"); rec.Code != http.StatusOK {
		t.Errorf("style.css status %d", rec.Code)
	}
	if rec := get(t, h, "/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("/nope status %d", rec.Code)
	}
}

func TestAPIAvoidAmbiguous(t *testing.T) {
	h := newTestServer(t)
	rec := get(t, h, "/api/generate?lang=de&case=title&sep=digit&digit=on&symbol=on&noamb=on&count=20")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var res result
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.ListSize >= 8192 {
		t.Errorf("wordlist not filtered: %d", res.ListSize)
	}
	for _, p := range res.Passphrases {
		if strings.ContainsAny(p, "01|!I") {
			t.Errorf("%q contains ambiguous characters", p)
		}
	}
	if rec := get(t, h, "/?noamb=on"); !strings.Contains(rec.Body.String(), `name="noamb" value="on" checked`) {
		t.Error("checkbox not rendered as checked")
	}
}
