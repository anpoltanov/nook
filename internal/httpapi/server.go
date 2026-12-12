// Package httpapi is the HTTP server. This skeleton serves a health check
// and the embedded placeholder page. Product routes are not here yet.
package httpapi

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/anpoltanov/nook/internal/store"
)

func init() {
	// Go already knows this type. Setting it keeps the manifest explicit
	// if a future toolchain does not.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// New returns the root handler.
func New(log *slog.Logger, st store.Store, assets fs.FS) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeHealth(w, r, st)
	})
	mux.Handle("GET /", http.FileServer(http.FS(assets)))
	return logRequests(log, mux)
}

type healthBody struct {
	Status string `json:"status"`
}

func writeHealth(w http.ResponseWriter, r *http.Request, st store.Store) {
	status := http.StatusOK
	body := healthBody{Status: "ok"}
	if err := st.Ping(r.Context()); err != nil {
		status = http.StatusServiceUnavailable
		body.Status = "unavailable"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &capture{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		level := slog.LevelInfo
		if r.URL.Path == "/healthz" {
			level = slog.LevelDebug
		}
		log.Log(r.Context(), level, "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

type capture struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (c *capture) WriteHeader(code int) {
	if c.wrote {
		return
	}
	c.status = code
	c.wrote = true
	c.ResponseWriter.WriteHeader(code)
}

func (c *capture) Write(b []byte) (int, error) {
	if !c.wrote {
		c.WriteHeader(http.StatusOK)
	}
	return c.ResponseWriter.Write(b)
}
