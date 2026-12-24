// Package httpapi is the HTTP server.
package httpapi

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/anpoltanov/nook/internal/auth"
	"github.com/anpoltanov/nook/internal/live"
	"github.com/anpoltanov/nook/internal/store"
)

func init() {
	// Go already knows this type. Setting it keeps the manifest explicit
	// if a future toolchain does not.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// Options configures cookies, defaults for new users, and limits.
// Zero values use the production defaults. Tests pass shorter limits and
// fast password hashing.
type Options struct {
	CookieSecure     bool
	DefaultLocale    string
	DefaultTimezone  string
	Passwords        auth.Params
	UsernameFailures int
	IPAttempts       int
	LimitWindow      time.Duration
	BearerPerMin     int
	// eventInterval is the stream heartbeat. Tests set a short one.
	// Production leaves it zero, which means 25 seconds.
	eventInterval time.Duration
}

type server struct {
	log        *slog.Logger
	st         store.Store
	opt        Options
	passwords  auth.Params
	users      *limiter
	ips        *limiter
	bearer     *limiter
	bearerFail *limiter
	dummyOnce  sync.Once
	dummy      string
	hub        *live.Hub
}

// New returns the root handler.
func New(log *slog.Logger, st store.Store, assets fs.FS, opt Options) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	if opt.DefaultLocale == "" {
		opt.DefaultLocale = "en"
	}
	if opt.DefaultTimezone == "" {
		opt.DefaultTimezone = "UTC"
	}
	passwords := opt.Passwords
	if passwords.Memory == 0 {
		passwords = auth.Recommended()
	}
	window := opt.LimitWindow
	if window == 0 {
		window = 15 * time.Minute
	}
	userMax := opt.UsernameFailures
	if userMax == 0 {
		userMax = 8
	}
	ipMax := opt.IPAttempts
	if ipMax == 0 {
		ipMax = 60
	}
	bearerMax := opt.BearerPerMin
	if bearerMax == 0 {
		bearerMax = 120
	}
	s := &server{
		log:        log,
		st:         st,
		opt:        opt,
		passwords:  passwords,
		users:      newLimiter(userMax, window),
		ips:        newLimiter(ipMax, window),
		bearer:     newLimiter(bearerMax, time.Minute),
		bearerFail: newLimiter(60, time.Minute),
		hub:        live.New(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeHealth(w, r, st)
	})
	mux.HandleFunc("GET /api/v1/setup", s.getSetup)
	mux.HandleFunc("POST /api/v1/setup", s.postSetup)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.HandleFunc("GET /api/v1/me", s.me)
	mux.HandleFunc("PATCH /api/v1/me", s.patchMe)
	mux.HandleFunc("POST /api/v1/me/password", s.changePassword)
	mux.HandleFunc("GET /api/v1/me/tokens", s.listTokens)
	mux.HandleFunc("POST /api/v1/me/tokens", s.createToken)
	mux.HandleFunc("DELETE /api/v1/me/tokens/{id}", s.revokeToken)
	mux.HandleFunc("GET /api/v1/users", s.listUsers)
	mux.HandleFunc("POST /api/v1/users", s.createUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}", s.patchUser)
	mux.HandleFunc("DELETE /api/v1/users/{id}", s.deleteUser)
	mux.HandleFunc("GET /api/v1/i18n/{locale}", s.catalog)
	mux.HandleFunc("GET /api/v1/boards", s.listBoards)
	mux.HandleFunc("POST /api/v1/boards", s.createBoard)
	mux.HandleFunc("GET /api/v1/boards/{id}", s.getBoard)
	mux.HandleFunc("PATCH /api/v1/boards/{id}", s.patchBoard)
	mux.HandleFunc("POST /api/v1/boards/{id}/archive", s.archiveBoard)
	mux.HandleFunc("DELETE /api/v1/boards/{id}", s.deleteBoard)
	mux.HandleFunc("GET /api/v1/boards/{id}/events", s.boardEvents)
	mux.HandleFunc("POST /api/v1/boards/{id}/members", s.addMember)
	mux.HandleFunc("PATCH /api/v1/boards/{id}/members/{userID}", s.updateMember)
	mux.HandleFunc("DELETE /api/v1/boards/{id}/members/{userID}", s.removeMember)
	mux.HandleFunc("POST /api/v1/boards/{id}/lists", s.addColumn)
	mux.HandleFunc("PATCH /api/v1/lists/{id}", s.renameColumn)
	mux.HandleFunc("POST /api/v1/lists/{id}/move", s.moveColumn)
	mux.HandleFunc("POST /api/v1/lists/{id}/remove", s.removeColumn)
	mux.HandleFunc("POST /api/v1/boards/{id}/tags", s.createTag)
	mux.HandleFunc("PATCH /api/v1/tags/{id}", s.updateTag)
	mux.HandleFunc("DELETE /api/v1/tags/{id}", s.deleteTag)
	mux.HandleFunc("POST /api/v1/boards/{id}/cards", s.createCard)
	mux.HandleFunc("PATCH /api/v1/cards/{id}", s.updateCard)
	mux.HandleFunc("POST /api/v1/cards/{id}/move", s.moveCard)
	mux.HandleFunc("POST /api/v1/cards/{id}/link", s.linkCard)
	mux.HandleFunc("POST /api/v1/cards/{id}/archive", s.archiveCard)
	mux.HandleFunc("DELETE /api/v1/cards/{id}", s.deleteCard)
	mux.HandleFunc("POST /api/v1/boards/{id}/fields", s.createField)
	mux.HandleFunc("PATCH /api/v1/fields/{id}", s.updateField)
	mux.HandleFunc("DELETE /api/v1/fields/{id}", s.deleteField)
	mux.HandleFunc("POST /api/v1/cards/{id}/checklists", s.createChecklist)
	mux.HandleFunc("PATCH /api/v1/checklists/{id}", s.updateChecklist)
	mux.HandleFunc("DELETE /api/v1/checklists/{id}", s.deleteChecklist)
	mux.HandleFunc("POST /api/v1/checklists/{id}/items", s.createChecklistItem)
	mux.HandleFunc("PATCH /api/v1/checklist-items/{id}", s.updateChecklistItem)
	mux.HandleFunc("DELETE /api/v1/checklist-items/{id}", s.deleteChecklistItem)
	mux.HandleFunc("GET /api/v1/boards/{id}/search", s.searchBoard)
	mux.HandleFunc("GET /api/v1/cards/{id}/comments", s.listComments)
	mux.HandleFunc("POST /api/v1/cards/{id}/comments", s.createComment)
	mux.HandleFunc("PATCH /api/v1/comments/{id}", s.updateComment)
	mux.HandleFunc("DELETE /api/v1/comments/{id}", s.deleteComment)
	mux.HandleFunc("POST /api/v1/preview/markdown", s.previewMarkdown)
	mux.Handle("GET /", spaHandler(assets))
	return securityHeaders(logRequests(log, mux))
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

func spaHandler(assets fs.FS) http.Handler {
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" || name == "." {
			files.ServeHTTP(w, r)
			return
		}
		if _, err := fs.Stat(assets, name); err != nil {
			if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" {
				writeError(w, http.StatusNotFound, "not_found")
				return
			}
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
			clone := r.Clone(r.Context())
			clone.URL.Path = "/"
			files.ServeHTTP(w, clone)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'; manifest-src 'self'; base-uri 'self'; frame-ancestors 'none'")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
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

func (c *capture) Flush() {
	if !c.wrote {
		c.WriteHeader(http.StatusOK)
	}
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (c *capture) Unwrap() http.ResponseWriter {
	return c.ResponseWriter
}
