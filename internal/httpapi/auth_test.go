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

	"github.com/anpoltanov/nook/internal/auth"
	"github.com/anpoltanov/nook/internal/store/sqlite"
	"github.com/anpoltanov/nook/web"
)

func TestSetupLoginProfileAndTokens(t *testing.T) {
	h := testAPI(t, Options{
		Passwords:        auth.FastParams(),
		UsernameFailures: 3,
		IPAttempts:       20,
		CookieSecure:     true,
	})
	c := &api{h: h}

	rec := c.call(http.MethodGet, "/api/v1/setup", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"needed":true`) {
		t.Fatalf("setup %d %s", rec.Code, rec.Body.String())
	}

	rec = c.call(http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "Andrey", "password": "a-long-secret", "display_name": "Andrey",
	}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "argon2") || strings.Contains(rec.Body.String(), "a-long-secret") {
		t.Fatalf("response leaked a secret: %s", rec.Body.String())
	}
	var admin userResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &admin); err != nil {
		t.Fatal(err)
	}
	if !admin.IsAdmin || admin.Username != "andrey" || admin.Theme != "auto" {
		t.Fatalf("admin %+v", admin)
	}
	session := cookieByName(rec, sessionCookie)
	csrf := cookieByName(rec, csrfCookie)
	if session == nil || !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie %#v", session)
	}
	if csrf == nil || csrf.HttpOnly || !csrf.Secure {
		t.Fatalf("csrf cookie %#v", csrf)
	}

	rec = c.call(http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "other", "password": "another-long-secret",
	}, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "setup_closed") {
		t.Fatalf("second setup %d %s", rec.Code, rec.Body.String())
	}

	rec = c.call(http.MethodGet, "/api/v1/me", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("me %d %s", rec.Code, rec.Body.String())
	}

	bare := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"locale":"ru"}`))
	for _, ck := range c.jar {
		bare.AddCookie(ck)
	}
	out := httptest.NewRecorder()
	h.ServeHTTP(out, bare)
	if out.Code != http.StatusForbidden || !strings.Contains(out.Body.String(), "csrf") {
		t.Fatalf("csrf %d %s", out.Code, out.Body.String())
	}

	rec = c.call(http.MethodPatch, "/api/v1/me", map[string]string{
		"locale": "ru", "theme": "dark", "timezone": "Europe/Moscow", "display_name": "Андрей",
	}, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"locale":"ru"`) {
		t.Fatalf("patch %d %s", rec.Code, rec.Body.String())
	}

	rec = c.call(http.MethodPost, "/api/v1/me/password", map[string]string{
		"current_password": "wrong-password", "new_password": "another-long-secret",
	}, "")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "current_password") {
		t.Fatalf("bad password %d %s", rec.Code, rec.Body.String())
	}
	rec = c.call(http.MethodPost, "/api/v1/me/password", map[string]string{
		"current_password": "a-long-secret", "new_password": "another-long-secret",
	}, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("password %d %s", rec.Code, rec.Body.String())
	}

	rec = c.call(http.MethodPost, "/api/v1/me/tokens", map[string]string{"name": "owui"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("token %d %s", rec.Code, rec.Body.String())
	}
	var created tokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Token, "nok_") || !strings.HasPrefix(created.Prefix, "nok_") {
		t.Fatalf("token %+v", created)
	}
	secret := created.Token

	rec = c.call(http.MethodGet, "/api/v1/me/tokens", nil, "")
	if strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("list returned the secret: %s", rec.Body.String())
	}

	bearer := &api{h: h}
	rec = bearer.call(http.MethodPatch, "/api/v1/me", map[string]string{"theme": "light"}, "Bearer "+secret)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"theme":"light"`) {
		t.Fatalf("bearer %d %s", rec.Code, rec.Body.String())
	}

	rec = c.call(http.MethodPost, "/api/v1/users", map[string]string{
		"username": "mira", "password": "mira-password", "display_name": "Mira",
	}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("user %d %s", rec.Code, rec.Body.String())
	}
	var mira userResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &mira); err != nil {
		t.Fatal(err)
	}

	miraClient := &api{h: h}
	rec = miraClient.call(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "mira", "password": "mira-password",
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("mira login %d %s", rec.Code, rec.Body.String())
	}
	rec = miraClient.call(http.MethodPost, "/api/v1/users", map[string]string{
		"username": "lev", "password": "lev-password",
	}, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin %d %s", rec.Code, rec.Body.String())
	}

	off := false
	rec = c.call(http.MethodPatch, "/api/v1/users/"+itoa(admin.ID), map[string]any{"is_admin": off}, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "first_admin") {
		t.Fatalf("first admin %d %s", rec.Code, rec.Body.String())
	}
	rec = c.call(http.MethodPatch, "/api/v1/users/"+itoa(mira.ID), map[string]any{"disabled": true}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("disable %d %s", rec.Code, rec.Body.String())
	}
	rec = miraClient.call(http.MethodGet, "/api/v1/me", nil, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("disabled session %d %s", rec.Code, rec.Body.String())
	}

	rec = c.call(http.MethodDelete, "/api/v1/me/tokens/"+itoa(created.ID), nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke %d %s", rec.Code, rec.Body.String())
	}
	rec = bearer.call(http.MethodGet, "/api/v1/me", nil, "Bearer "+secret)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked bearer %d %s", rec.Code, rec.Body.String())
	}

	rec = c.call(http.MethodPost, "/api/v1/auth/logout", nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout %d %s", rec.Code, rec.Body.String())
	}
	rec = c.call(http.MethodGet, "/api/v1/me", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("after logout %d %s", rec.Code, rec.Body.String())
	}
}

func TestPasswordChangeRevokesOtherSessionsAndTokens(t *testing.T) {
	h := testAPI(t, Options{Passwords: auth.FastParams()})
	current := &api{h: h}
	if rec := current.call(http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "andrey", "password": "a-long-secret",
	}, ""); rec.Code != http.StatusCreated {
		t.Fatalf("setup %d %s", rec.Code, rec.Body.String())
	}
	other := &api{h: h}
	if rec := other.call(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "andrey", "password": "a-long-secret",
	}, ""); rec.Code != http.StatusOK {
		t.Fatalf("second login %d %s", rec.Code, rec.Body.String())
	}
	rec := current.call(http.MethodPost, "/api/v1/me/tokens", map[string]string{"name": "phone"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("token %d %s", rec.Code, rec.Body.String())
	}
	var created tokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = current.call(http.MethodPost, "/api/v1/me/password", map[string]string{
		"current_password": "a-long-secret", "new_password": "another-long-secret",
	}, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("password %d %s", rec.Code, rec.Body.String())
	}
	if rec := current.call(http.MethodGet, "/api/v1/me", nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("current session %d %s", rec.Code, rec.Body.String())
	}
	if rec := other.call(http.MethodGet, "/api/v1/me", nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("other session %d %s", rec.Code, rec.Body.String())
	}
	if rec := (&api{h: h}).call(http.MethodGet, "/api/v1/me", nil, "Bearer "+created.Token); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token after password change %d %s", rec.Code, rec.Body.String())
	}
}

func TestLogoutDeletesCookieSessionWhenBearerIsPresent(t *testing.T) {
	h := testAPI(t, Options{Passwords: auth.FastParams()})
	c := &api{h: h}
	if rec := c.call(http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "andrey", "password": "a-long-secret",
	}, ""); rec.Code != http.StatusCreated {
		t.Fatalf("setup %d %s", rec.Code, rec.Body.String())
	}
	rec := c.call(http.MethodPost, "/api/v1/me/tokens", map[string]string{"name": "phone"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("token %d %s", rec.Code, rec.Body.String())
	}
	var created tokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	saved := copyCookies(c.jar)
	rec = c.call(http.MethodPost, "/api/v1/auth/logout", nil, "Bearer "+created.Token)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout %d %s", rec.Code, rec.Body.String())
	}
	stale := &api{h: h, jar: saved}
	if rec := stale.call(http.MethodGet, "/api/v1/me", nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cookie session survived logout %d %s", rec.Code, rec.Body.String())
	}
}

func copyCookies(in []*http.Cookie) []*http.Cookie {
	out := make([]*http.Cookie, len(in))
	for i, ck := range in {
		clone := *ck
		out[i] = &clone
	}
	return out
}

func TestBearerRateLimitIsPerToken(t *testing.T) {
	h := testAPI(t, Options{Passwords: auth.FastParams(), BearerPerMin: 2})
	c := &api{h: h}
	if rec := c.call(http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "andrey", "password": "a-long-secret",
	}, ""); rec.Code != http.StatusCreated {
		t.Fatalf("setup %d %s", rec.Code, rec.Body.String())
	}
	mint := func(name string) string {
		t.Helper()
		rec := c.call(http.MethodPost, "/api/v1/me/tokens", map[string]string{"name": name}, "")
		if rec.Code != http.StatusCreated {
			t.Fatalf("token %s %d %s", name, rec.Code, rec.Body.String())
		}
		var created tokenResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		return created.Token
	}
	first := mint("one")
	second := mint("two")
	caller := &api{h: h}
	for i := 0; i < 2; i++ {
		if rec := caller.call(http.MethodGet, "/api/v1/me", nil, "Bearer "+first); rec.Code != http.StatusOK {
			t.Fatalf("first token call %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if rec := caller.call(http.MethodGet, "/api/v1/me", nil, "Bearer "+first); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("first token limit %d %s", rec.Code, rec.Body.String())
	}
	if rec := caller.call(http.MethodGet, "/api/v1/me", nil, "Bearer "+second); rec.Code != http.StatusOK {
		t.Fatalf("second token %d %s", rec.Code, rec.Body.String())
	}
}

func TestLoginRateLimit(t *testing.T) {
	h := testAPI(t, Options{Passwords: auth.FastParams(), UsernameFailures: 2, IPAttempts: 20})
	c := &api{h: h}
	if rec := c.call(http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "andrey", "password": "a-long-secret",
	}, ""); rec.Code != http.StatusCreated {
		t.Fatalf("setup %d %s", rec.Code, rec.Body.String())
	}
	anon := &api{h: h}
	rec := anon.call(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "andrey", "password": "wrong-password",
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("first %d %s", rec.Code, rec.Body.String())
	}
	rec = anon.call(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "andrey", "password": "wrong-password",
	}, "")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("limited %d retry %q body %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
}

func TestCatalogAndSecurityHeaders(t *testing.T) {
	h := testAPI(t, Options{Passwords: auth.FastParams()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/i18n/ru", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Настройки") {
		t.Fatalf("catalog %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("frame %q", rec.Header().Get("X-Frame-Options"))
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/i18n/fr", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("fr %d", rec.Code)
	}
}

type api struct {
	h   http.Handler
	jar []*http.Cookie
}

func (c *api) call(method, path string, body any, authz string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			panic(err)
		}
		reader = bytes.NewReader(buf)
	}
	req := httptest.NewRequest(method, path, reader)
	for _, ck := range c.jar {
		req.AddCookie(ck)
	}
	if authz == "" && method != http.MethodGet && method != http.MethodHead {
		if csrf := cookieByNameFrom(c.jar, csrfCookie); csrf != nil {
			req.Header.Set(csrfHeader, csrf.Value)
		}
	}
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	c.absorb(rec)
	return rec
}

func (c *api) absorb(rec *httptest.ResponseRecorder) {
	jar := map[string]*http.Cookie{}
	for _, ck := range c.jar {
		jar[ck.Name] = ck
	}
	for _, ck := range rec.Result().Cookies() {
		if ck.MaxAge < 0 {
			delete(jar, ck.Name)
			continue
		}
		jar[ck.Name] = ck
	}
	c.jar = c.jar[:0]
	for _, ck := range jar {
		c.jar = append(c.jar, ck)
	}
}

func cookieByName(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	return cookieByNameFrom(rec.Result().Cookies(), name)
}

func cookieByNameFrom(cookies []*http.Cookie, name string) *http.Cookie {
	for _, ck := range cookies {
		if ck.Name == name {
			return ck
		}
	}
	return nil
}

func itoa(id int64) string {
	return jsonNumber(id)
}

func jsonNumber(id int64) string {
	b, _ := json.Marshal(id)
	return string(b)
}

func testAPI(t *testing.T, opt Options) http.Handler {
	t.Helper()
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "kanban.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(log, st, web.FS(), opt)
}
