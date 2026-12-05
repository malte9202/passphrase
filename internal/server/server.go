// Package server provides the HTTP handlers of the passphrase web app.
package server

import (
	"encoding/json"
	"html/template"
	"io/fs"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"passphrase/internal/generator"
	"passphrase/web"
	"passphrase/wordlists"
)

// Server holds the loaded word lists and templates.
type Server struct {
	lists  []*wordlists.List
	byID   map[string]*wordlists.List
	tmpl   *template.Template
	static http.Handler
}

// New creates a Server.
func New(lists []*wordlists.List) (*Server, error) {
	tmpl, err := template.ParseFS(web.Templates, "templates/*.html")
	if err != nil {
		return nil, err
	}
	staticFS, err := fs.Sub(web.Static, "static")
	if err != nil {
		return nil, err
	}
	s := &Server{
		lists:  lists,
		byID:   make(map[string]*wordlists.List),
		tmpl:   tmpl,
		static: http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))),
	}
	for _, l := range lists {
		s.byID[l.ID] = l
	}
	return s, nil
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /api/generate", s.handleAPI)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.Handle("GET /static/", s.static)
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		// Generated passphrases must never be cached anywhere.
		if r.URL.Path == "/" || r.URL.Path == "/api/generate" {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// request bundles parsed form values.
type request struct {
	Lang string
	Opts generator.Options
}

// parse reads options from query parameters, falling back to defaults.
// Parse errors are reported so the user sees what went wrong.
func (s *Server) parse(q url.Values) (request, error) {
	req := request{Lang: s.lists[0].ID, Opts: generator.DefaultOptions()}
	if v := q.Get("lang"); v != "" {
		req.Lang = v
	}
	var err error
	intParam := func(name string, dst *int) {
		if v := q.Get(name); v != "" && err == nil {
			var n int
			n, err = strconv.Atoi(v)
			if err != nil {
				err = &paramError{name}
				return
			}
			*dst = n
		}
	}
	intParam("words", &req.Opts.Words)
	intParam("count", &req.Opts.Count)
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

type paramError struct{ name string }

func (e *paramError) Error() string { return "ungültiger Wert für Parameter " + e.name }

func isTrue(v string) bool {
	b, _ := strconv.ParseBool(v)
	return b || v == "on"
}

type result struct {
	Passphrases []string `json:"passphrases"`
	Entropy     float64  `json:"entropy_bits"`
	Strength    string   `json:"strength"`
	WordList    string   `json:"wordlist"`
	ListSize    int      `json:"wordlist_size"`
}

func (s *Server) generate(req request) (result, error) {
	list := s.byID[req.Lang]
	gen := generator.New(list.Words)
	phrases, err := gen.Generate(req.Opts)
	if err != nil {
		return result{}, err
	}
	size := len(gen.Words(req.Opts))
	bits := generator.Entropy(req.Opts, size)
	return result{
		Passphrases: phrases,
		Entropy:     math.Round(bits*10) / 10,
		Strength:    generator.Strength(bits),
		WordList:    list.Name,
		ListSize:    size,
	}, nil
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	req, err := s.parse(r.URL.Query())
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	res, err := s.generate(req)
	if err != nil {
		log.Printf("generate: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "interner Fehler"})
		return
	}
	json.NewEncoder(w).Encode(res)
}

type pageData struct {
	Lists    []*wordlists.List
	Req      request
	Result   *result
	Error    string
	MinWords int
	MaxWords int
	MaxCount int
	MaxSep   int
	Symbols  string
	Ambig    string
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data := pageData{
		Lists:    s.lists,
		MinWords: generator.MinWords,
		MaxWords: generator.MaxWords,
		MaxCount: generator.MaxCount,
		MaxSep:   generator.MaxSepLength,
		Symbols:  generator.Symbols,
		Ambig:    generator.Ambiguous,
	}
	req, err := s.parse(r.URL.Query())
	data.Req = req
	status := http.StatusOK
	if err != nil {
		data.Error = err.Error()
		status = http.StatusBadRequest
	} else if res, err := s.generate(req); err != nil {
		log.Printf("generate: %v", err)
		data.Error = "interner Fehler"
		status = http.StatusInternalServerError
	} else {
		data.Result = &res
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		log.Printf("template: %v", err)
	}
}
