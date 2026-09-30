// Package web serves the DQM: Synth JSON API and the embedded browser UI.
package web

import (
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/FizzyGalacticus/dqm-synth/internal/refresh"
)

//go:embed all:ui
var uiFS embed.FS

const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; " +
	"font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

// Option configures a Server.
type Option func(*Server)

// WithLogger sets the request logger.
func WithLogger(l *slog.Logger) Option {
	return func(s *Server) { s.logger = l }
}

// WithVersion sets the version reported by /api/status.
func WithVersion(v string) Option {
	return func(s *Server) { s.version = v }
}

// WithImageProxy sets the image proxy served at /img. Pass nil to disable it.
func WithImageProxy(p *ImageProxy) Option {
	return func(s *Server) { s.images = p }
}

// Server routes API, image and UI requests.
type Server struct {
	data    refresh.Provider
	images  *ImageProxy
	logger  *slog.Logger
	version string
	handler http.Handler
}

var _ http.Handler = (*Server)(nil)

// NewServer returns a Server backed by the given data provider.
func NewServer(data refresh.Provider, opts ...Option) *Server {
	s := &Server{
		data:    data,
		images:  NewImageProxy(),
		logger:  slog.New(slog.DiscardHandler),
		version: "dev",
	}
	for _, opt := range opts {
		opt(s)
	}
	s.handler = s.routes()
	return s
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	api := &api{data: s.data, version: s.version}

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /api/status", api.status)
	mux.HandleFunc("GET /api/monsters", api.search)
	mux.HandleFunc("GET /api/monsters/{number}", api.monster)
	mux.HandleFunc("GET /api/tree/{number}", api.tree)
	mux.HandleFunc("GET /api/lineage/{number}", api.lineage)
	mux.HandleFunc("GET /api/families", api.families)
	mux.HandleFunc("GET /api/families/{name}", api.family)
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	if s.images != nil {
		mux.Handle("GET /img", s.images)
	}
	static := staticHandler()
	// Browsers request /favicon.ico by default; answer with the PNG icon.
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/favicon.png"
		static.ServeHTTP(w, r)
	})
	mux.Handle("GET /", static)

	return s.logRequests(securityHeaders(mux))
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func staticHandler() http.Handler {
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		// The embed directive guarantees the directory exists.
		panic(err)
	}
	files := http.FileServerFS(sub)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Embedded files have no modification time, so ask browsers to
		// revalidate rather than cache stale UI after an upgrade.
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.logger.Debug("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start),
		)
	})
}
