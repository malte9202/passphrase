// Package server provides the HTTP handlers of the passphrase web app.
//
// With JavaScript, passphrases are generated in the browser: the server
// only serves the page and the word lists. Without JavaScript the form is
// submitted (with gen=1) and the server generates the passphrases. The JSON
// API /api/generate is meant for scripts.
package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/malte9202/passphrase/internal/generator"
	"github.com/malte9202/passphrase/internal/i18n"
	"github.com/malte9202/passphrase/internal/ratelimit"
	"github.com/malte9202/passphrase/web"
	"github.com/malte9202/passphrase/wordlists"
)

// Config controls deployment related behavior.
type Config struct {
	// TrustProxy takes the client IP from the last X-Forwarded-For entry.
	// Enable only behind a reverse proxy that sets this header.
	TrustProxy bool
	// HSTS sends Strict-Transport-Security even if the request did not
	// arrive via TLS (for TLS terminated at a reverse proxy).
	HSTS bool
	// RateLimit is the number of server-side generations allowed per
	// second and client; RateBurst the burst size. RateLimit <= 0 disables
	// rate limiting.
	RateLimit float64
	RateBurst int
}

// DefaultConfig returns the default configuration.
func DefaultConfig() Config {
	return Config{RateLimit: 1, RateBurst: 20}
}

// Server holds the loaded word lists and templates.
type Server struct {
	cfg      Config
	lists    []*wordlists.List
	byID     map[string]*wordlists.List
	listJSON map[string]jsonFile
	tmpl     *template.Template
	static   http.Handler
	limiter  *ratelimit.Limiter
}

type jsonFile struct {
	data []byte
	etag string
}

// New creates a Server.
func New(lists []*wordlists.List, cfg Config) (*Server, error) {
	if len(lists) == 0 {
		return nil, errors.New("no word lists")
	}
	tmpl, err := template.ParseFS(web.Templates, "templates/*.html")
	if err != nil {
		return nil, err
	}
	staticFS, err := fs.Sub(web.Static, "static")
	if err != nil {
		return nil, err
	}
	s := &Server{
		cfg:      cfg,
		lists:    lists,
		byID:     make(map[string]*wordlists.List),
		listJSON: make(map[string]jsonFile),
		tmpl:     tmpl,
		static:   http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))),
	}
	if cfg.RateLimit > 0 {
		s.limiter = ratelimit.New(cfg.RateLimit, cfg.RateBurst)
	}
	for _, l := range lists {
		s.byID[l.ID] = l
		data, err := json.Marshal(map[string]any{"id": l.ID, "name": l.Name, "words": l.Words})
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		s.listJSON[l.ID] = jsonFile{data: data, etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
	}
	return s, nil
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /api/generate", s.handleAPI)
	mux.HandleFunc("GET /wordlists/{file}", s.handleWordlist)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.Handle("GET /static/", s.static)
	return s.securityHeaders(mux)
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if r.TLS != nil || s.cfg.HSTS {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		// Pages and API responses may contain passphrases: never cache.
		if r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP returns the address used for rate limiting.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			// The last entry is the one added by our own proxy; earlier
			// entries are supplied by the client and can be forged.
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// allow applies the rate limit and writes Retry-After if exceeded.
func (s *Server) allow(w http.ResponseWriter, r *http.Request) bool {
	if s.limiter == nil {
		return true
	}
	ok, wait := s.limiter.Allow(s.clientIP(r))
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	}
	return ok
}

// request bundles parsed form values.
type request struct {
	Lang string
	Opts generator.Options
}

type paramError struct{ name string }

func (e *paramError) Error() string { return "invalid parameter " + e.name }

// parse reads options from query parameters, falling back to defaults.
func (s *Server) parse(q url.Values) (request, error) {
	req := request{Lang: s.lists[0].ID, Opts: generator.DefaultOptions()}
	if v := q.Get("lang"); v != "" {
		req.Lang = v
	}
	var err error
	intParam := func(name string, dst *int) {
		v := q.Get(name)
		if v == "" || err != nil {
			return
		}
		n, e := strconv.Atoi(v)
		if e != nil {
			err = &paramError{name}
			return
		}
		*dst = n
	}
	intParam("words", &req.Opts.Words)
	intParam("count", &req.Opts.Count)
	intParam("minlen", &req.Opts.MinLength)
	if v := q.Get("sep"); v != "" {
		req.Opts.Separator = v
	}
	req.Opts.CustomSep = q.Get("custom")
	if v := q.Get("case"); v != "" {
		req.Opts.Case = v
	}
	req.Opts.AppendDigit = isTrue(q.Get("digit"))
	req.Opts.AppendSymbol = isTrue(q.Get("symbol"))
	req.Opts.AvoidAmbiguous = isTrue(q.Get("noamb"))
	if err != nil {
		return req, err
	}
	if _, ok := s.byID[req.Lang]; !ok {
		return req, &paramError{"lang"}
	}
	return req, req.Opts.Validate()
}

func isTrue(v string) bool {
	b, _ := strconv.ParseBool(v)
	return b || v == "on"
}

// errorArgs are the format arguments of the translated error messages.
var errorArgs = map[string][]any{
	generator.ErrWordsRange:      {generator.MinWords, generator.MaxWords},
	generator.ErrCountRange:      {generator.MinCount, generator.MaxCount},
	generator.ErrMinLengthRange:  {generator.MaxMinLength},
	generator.ErrCustomTooLong:   {generator.MaxSepLength},
	generator.ErrCustomAmbiguous: {generator.Ambiguous},
}

// errorText translates err for display.
func errorText(c i18n.Catalog, err error) string {
	var pe *paramError
	if errors.As(err, &pe) {
		return c.T("err_param", pe.name)
	}
	codes := generator.Codes(err)
	if len(codes) == 0 {
		return c.T("err_internal")
	}
	msgs := make([]string, len(codes))
	for i, code := range codes {
		msgs[i] = c.T("err_"+code, errorArgs[code]...)
	}
	return strings.Join(msgs, " ")
}

// isUserError reports whether err was caused by invalid input.
func isUserError(err error) bool {
	var pe *paramError
	return errors.As(err, &pe) || len(generator.Codes(err)) > 0
}

type apiResult struct {
	Passphrases []string `json:"passphrases"`
	Entropy     float64  `json:"entropy_bits"`
	Strength    string   `json:"strength"`
	CrackTime   float64  `json:"crack_time_seconds"`
	WordList    string   `json:"wordlist"`
	ListSize    int      `json:"wordlist_size"`
}

type apiError struct {
	Error string   `json:"error"`
	Codes []string `json:"codes,omitempty"`
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	c := i18n.Get(i18n.Detect(r))
	writeErr := func(status int, err error, msg string) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(apiError{Error: msg, Codes: generator.Codes(err)})
	}
	if !s.allow(w, r) {
		writeErr(http.StatusTooManyRequests, nil, c.T("err_rate"))
		return
	}
	req, err := s.parse(r.URL.Query())
	if err != nil {
		writeErr(http.StatusBadRequest, err, errorText(c, err))
		return
	}
	list := s.byID[req.Lang]
	gen := generator.New(list.Words)
	a, err := gen.Analyze(req.Opts)
	if err == nil {
		var phrases []string
		phrases, err = gen.Generate(req.Opts)
		if err == nil {
			json.NewEncoder(w).Encode(apiResult{
				Passphrases: phrases,
				Entropy:     round1(a.Bits),
				Strength:    generator.Strength(a.Bits),
				CrackTime:   generator.CrackSeconds(a.Bits),
				WordList:    list.Name,
				ListSize:    a.ListSize,
			})
			return
		}
	}
	if isUserError(err) {
		writeErr(http.StatusBadRequest, err, errorText(c, err))
		return
	}
	log.Printf("generate: %v", err)
	writeErr(http.StatusInternalServerError, nil, c.T("err_internal"))
}

func (s *Server) handleWordlist(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutSuffix(r.PathValue("file"), ".json")
	f, found := s.listJSON[id]
	if !ok || !found {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=86400")
	h.Set("ETag", f.etag)
	if r.Header.Get("If-None-Match") == f.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Write(f.data)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// jsConfig is passed to web/static/passgen.js as JSON.
type jsConfig struct {
	MinWords             int               `json:"minWords"`
	MaxWords             int               `json:"maxWords"`
	MinCount             int               `json:"minCount"`
	MaxCount             int               `json:"maxCount"`
	MaxSepLength         int               `json:"maxSepLength"`
	MaxMinLength         int               `json:"maxMinLength"`
	Digits               string            `json:"digits"`
	Symbols              string            `json:"symbols"`
	SafeDigits           string            `json:"safeDigits"`
	SafeSymbols          string            `json:"safeSymbols"`
	Ambiguous            string            `json:"ambiguous"`
	FixedSeparators      map[string]string `json:"fixedSeparators"`
	MinLengthProbability float64           `json:"minLengthProbability"`
	GuessesPerSecond     float64           `json:"guessesPerSecond"`
	ErrorArgs            map[string][]any  `json:"errorArgs"`
	Messages             i18n.Catalog      `json:"messages"`
}

func newJSConfig(c i18n.Catalog) jsConfig {
	return jsConfig{
		MinWords:             generator.MinWords,
		MaxWords:             generator.MaxWords,
		MinCount:             generator.MinCount,
		MaxCount:             generator.MaxCount,
		MaxSepLength:         generator.MaxSepLength,
		MaxMinLength:         generator.MaxMinLength,
		Digits:               generator.Digits,
		Symbols:              generator.Symbols,
		SafeDigits:           generator.SafeDigits,
		SafeSymbols:          generator.SafeSymbols,
		Ambiguous:            generator.Ambiguous,
		FixedSeparators:      generator.FixedSeparators,
		MinLengthProbability: generator.MinLengthProbability,
		GuessesPerSecond:     generator.GuessesPerSecond,
		ErrorArgs:            errorArgs,
		Messages:             c,
	}
}

type analysisView struct {
	Bits      float64
	Strength  string // code
	Label     string // translated
	CrackTime string
	ListSize  int
}

type pageData struct {
	UI        string
	OtherUI   string
	Catalog   i18n.Catalog
	Lists     []*wordlists.List
	Req       request
	Analysis  *analysisView
	Phrases   []string
	ServerGen bool
	Error     string
	Config    jsConfig
}

// T translates key for the template.
func (p *pageData) T(key string) string { return p.Catalog.T(key) }

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	ui := i18n.Detect(r)
	c := i18n.Get(ui)
	data := &pageData{UI: ui, Catalog: c, Lists: s.lists, Config: newJSConfig(c)}
	for _, l := range i18n.Languages {
		if l != ui {
			data.OtherUI = l
			break
		}
	}
	q := r.URL.Query()
	status := http.StatusOK
	req, err := s.parse(q)
	data.Req = req
	if err == nil {
		gen := generator.New(s.byID[req.Lang].Words)
		var a generator.Analysis
		a, err = gen.Analyze(req.Opts)
		if err == nil {
			data.Analysis = &analysisView{
				Bits:      round1(a.Bits),
				Strength:  generator.Strength(a.Bits),
				Label:     c.T("strength_" + generator.Strength(a.Bits)),
				CrackTime: c.Duration(generator.CrackSeconds(a.Bits)),
				ListSize:  a.ListSize,
			}
			// Generate on the server only for an explicit form submit,
			// which happens only without JavaScript.
			if q.Get("gen") != "" {
				if s.allow(w, r) {
					data.Phrases, err = gen.Generate(req.Opts)
					data.ServerGen = err == nil
				} else {
					data.Error = c.T("err_rate")
					status = http.StatusTooManyRequests
				}
			}
		}
	}
	if err != nil {
		data.Error = errorText(c, err)
		status = http.StatusBadRequest
		if !isUserError(err) {
			log.Printf("generate: %v", err)
			status = http.StatusInternalServerError
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Language", ui)
	w.Header().Set("Vary", "Accept-Language")
	w.WriteHeader(status)
	if err := s.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		log.Printf("template: %v", err)
	}
}
