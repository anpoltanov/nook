package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anpoltanov/nook/internal/store/sqlite"
	"github.com/anpoltanov/nook/web"
)

func TestHealthz(t *testing.T) {
	h, st := testHandler(t)
	defer st.Close()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type %q", ct)
	}
	var body healthBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" {
		t.Fatalf("status body %#v", body)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("nosniff %q", rec.Header().Get("X-Content-Type-Options"))
	}
}

func TestHealthzClosedStore(t *testing.T) {
	h, st := testHandler(t)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestPlaceholderPage(t *testing.T) {
	h, st := testHandler(t)
	defer st.Close()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "nook") {
		t.Fatalf("body %s", rec.Body.String())
	}
	page := rec.Body.String()
	if !strings.Contains(page, "/manifest.webmanifest") {
		t.Fatal("page does not link the manifest")
	}
	if !strings.Contains(page, "/favicon.ico") || !strings.Contains(page, "/apple-touch-icon.png") {
		t.Fatal("page does not link the favicon and apple touch icon")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/manifest+json") {
		t.Fatalf("manifest content-type %q", ct)
	}
	var manifest map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["name"] != "nook" || manifest["display"] != "standalone" {
		t.Fatalf("manifest %#v", manifest)
	}
	icons, _ := manifest["icons"].([]any)
	var saw192, saw512, sawMaskable bool
	for _, raw := range icons {
		icon, _ := raw.(map[string]any)
		switch icon["sizes"] {
		case "192x192":
			saw192 = true
		case "512x512":
			saw512 = true
		}
		if purpose, _ := icon["purpose"].(string); strings.Contains(purpose, "maskable") {
			sawMaskable = true
		}
		src, _ := icon["src"].(string)
		if src == "" {
			t.Fatal("icon missing src")
		}
		got := get(t, h, src)
		if ct := got.Header().Get("Content-Type"); !strings.Contains(ct, "image/png") {
			t.Fatalf("%s content-type %q", src, ct)
		}
		if !bytes.HasPrefix(got.Body.Bytes(), []byte("\x89PNG")) {
			t.Fatalf("%s is not a png", src)
		}
	}
	if !saw192 || !saw512 || !sawMaskable {
		t.Fatalf("manifest icons %#v", manifest["icons"])
	}
	for _, path := range []string{"/favicon-32.png", "/apple-touch-icon.png"} {
		got := get(t, h, path)
		if ct := got.Header().Get("Content-Type"); !strings.Contains(ct, "image/png") {
			t.Fatalf("%s content-type %q", path, ct)
		}
		if !bytes.HasPrefix(got.Body.Bytes(), []byte("\x89PNG")) {
			t.Fatalf("%s is not a png", path)
		}
	}
	if ico := get(t, h, "/favicon.ico"); ico.Body.Len() < 16 {
		t.Fatal("favicon.ico empty")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/settings", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "nook") {
		t.Fatalf("spa status %d body %s", rec.Code, rec.Body.String())
	}
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status %d", path, rec.Code)
	}
	return rec
}

func testHandler(t *testing.T) (http.Handler, *sqlite.DB) {
	t.Helper()
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "kanban.db"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(log, st, web.FS(), Options{}), st
}
