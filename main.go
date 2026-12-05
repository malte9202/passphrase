// Command passphrase runs a web application that generates passphrases.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/malte9202/passphrase/internal/server"
	"github.com/malte9202/passphrase/wordlists"
)

func main() {
	def := server.DefaultConfig()
	addr := flag.String("addr", envOr("ADDR", ":8080"), "listen address (env ADDR)")
	certFile := flag.String("tls-cert", os.Getenv("TLS_CERT"), "TLS certificate file; enables HTTPS together with -tls-key (env TLS_CERT)")
	keyFile := flag.String("tls-key", os.Getenv("TLS_KEY"), "TLS private key file (env TLS_KEY)")
	hsts := flag.Bool("hsts", envBool("HSTS"), "send HSTS header even without direct TLS, e.g. behind an HTTPS reverse proxy (env HSTS)")
	trustProxy := flag.Bool("trust-proxy", envBool("TRUST_PROXY"), "use the last X-Forwarded-For entry as client IP; only behind a reverse proxy (env TRUST_PROXY)")
	rate := flag.Float64("rate", def.RateLimit, "server-side generations per second and client; 0 disables the limit")
	burst := flag.Int("burst", def.RateBurst, "burst size for -rate")
	flag.Parse()

	if (*certFile == "") != (*keyFile == "") {
		log.Fatal("-tls-cert and -tls-key must be given together")
	}

	lists, err := wordlists.All()
	if err != nil {
		log.Fatalf("load wordlists: %v", err)
	}
	srv, err := server.New(lists, server.Config{
		TrustProxy: *trustProxy,
		HSTS:       *hsts,
		RateLimit:  *rate,
		RateBurst:  *burst,
	})
	if err != nil {
		log.Fatalf("init server: %v", err)
	}

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		var err error
		if *certFile != "" {
			log.Printf("listening on https://%s", *addr)
			err = httpSrv.ListenAndServeTLS(*certFile, *keyFile)
		} else {
			log.Printf("listening on http://%s (no TLS: use a reverse proxy with HTTPS in production)", *addr)
			err = httpSrv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string) bool {
	b, _ := strconv.ParseBool(os.Getenv(key))
	return b
}
