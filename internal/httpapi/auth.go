package httpapi

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/anpoltanov/nook/internal/auth"
	"github.com/anpoltanov/nook/internal/store"
	"github.com/anpoltanov/nook/locales"
)

const (
	sessionCookie = "nook_session"
	csrfCookie    = "nook_csrf"
	csrfHeader    = "X-CSRF-Token"
	sessionTTL    = 30 * 24 * time.Hour
	touchGap      = 5 * time.Minute
)

type principal struct {
	User        store.User
	TokenPrefix string
	TokenHash   string
	Session     store.Session
}

func (s *server) authenticate(w http.ResponseWriter, r *http.Request, mutate bool) (principal, bool) {
	if header := r.Header.Get("Authorization"); header != "" {
		return s.authenticateBearer(w, r, header)
	}
	return s.authenticateCookie(w, r, mutate)
}

func (s *server) authenticateBearer(w http.ResponseWriter, r *http.Request, header string) (principal, bool) {
	p, status := s.checkBearer(r, header)
	if status != 0 {
		s.writeAuthStatus(w, status)
		return principal{}, false
	}
	return p, true
}

// checkBearer reports the principal and an HTTP status. Zero means success.
func (s *server) checkBearer(r *http.Request, header string) (principal, int) {
	scheme, token, ok := strings.Cut(header, " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		if !s.bearerFail.allow(time.Now(), clientIP(r)) {
			return principal{}, http.StatusTooManyRequests
		}
		return principal{}, http.StatusUnauthorized
	}
	sum := auth.HashSecret(token)
	tok, user, err := s.st.LookupAPIToken(r.Context(), sum)
	if errors.Is(err, store.ErrNotFound) {
		if !s.bearerFail.allow(time.Now(), clientIP(r)) {
			return principal{}, http.StatusTooManyRequests
		}
		return principal{}, http.StatusUnauthorized
	}
	if !s.bearer.allow(time.Now(), sum) {
		return principal{}, http.StatusTooManyRequests
	}
	if errors.Is(err, store.ErrDisabled) {
		return principal{}, http.StatusForbidden
	}
	if err != nil {
		s.log.Error("token lookup", "err", err.Error())
		return principal{}, http.StatusInternalServerError
	}
	if tok.LastUsedAt == nil || time.Since(*tok.LastUsedAt) >= touchGap {
		if err := s.st.TouchAPIToken(r.Context(), tok.ID, time.Now()); err != nil {
			s.log.Error("touch token", "err", err.Error())
		}
	}
	return principal{User: user, TokenPrefix: tok.Prefix, TokenHash: sum}, 0
}

func (s *server) writeAuthStatus(w http.ResponseWriter, status int) {
	switch status {
	case http.StatusTooManyRequests:
		writeRateLimited(w)
	case http.StatusForbidden:
		writeError(w, status, "disabled")
	case http.StatusInternalServerError:
		writeError(w, status, "internal")
	default:
		writeError(w, http.StatusUnauthorized, "unauthorized")
	}
}

func (s *server) authenticateCookie(w http.ResponseWriter, r *http.Request, mutate bool) (principal, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return principal{}, false
	}
	sess, user, err := s.st.LookupSession(r.Context(), auth.HashSecret(c.Value))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return principal{}, false
	}
	if errors.Is(err, store.ErrDisabled) {
		writeError(w, http.StatusForbidden, "disabled")
		return principal{}, false
	}
	if err != nil {
		s.log.Error("session lookup", "err", err.Error())
		writeError(w, http.StatusInternalServerError, "internal")
		return principal{}, false
	}
	if mutate && !csrfOK(r, sess.CSRF) {
		writeError(w, http.StatusForbidden, "csrf")
		return principal{}, false
	}
	if time.Since(sess.LastSeenAt) >= touchGap {
		exp := time.Now().Add(sessionTTL)
		if err := s.st.TouchSession(r.Context(), sess.TokenHash, time.Now(), exp); err != nil {
			s.log.Error("touch session", "err", err.Error())
		} else {
			s.setSessionCookies(w, c.Value, sess.CSRF, exp)
		}
	}
	return principal{User: user, Session: sess}, true
}

func csrfOK(r *http.Request, want string) bool {
	got := r.Header.Get(csrfHeader)
	if got == "" || want == "" || len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (s *server) setSessionCookies(w http.ResponseWriter, raw, csrf string, exp time.Time) {
	maxAge := int(time.Until(exp).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    raw,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.opt.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  exp,
		MaxAge:   maxAge,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookie,
		Value:    csrf,
		Path:     "/",
		Secure:   s.opt.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  exp,
		MaxAge:   maxAge,
	})
}

func (s *server) clearSession(w http.ResponseWriter) {
	for _, name := range []string{sessionCookie, csrfCookie} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			HttpOnly: name == sessionCookie,
			Secure:   s.opt.CookieSecure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
		})
	}
}

func (s *server) issueSession(w http.ResponseWriter, r *http.Request, userID, authVersion int64) error {
	raw, hash, csrf, err := auth.NewSessionSecret()
	if err != nil {
		return err
	}
	exp := time.Now().Add(sessionTTL)
	if err := s.st.CreateSession(r.Context(), store.NewSession{
		TokenHash:   hash,
		UserID:      userID,
		CSRF:        csrf,
		ExpiresAt:   exp,
		AuthVersion: authVersion,
	}); err != nil {
		return err
	}
	s.setSessionCookies(w, raw, csrf, exp)
	return nil
}

func (s *server) dummyHash() string {
	s.dummyOnce.Do(func() {
		encoded, err := auth.Hash("not-a-real-password", s.passwords)
		if err != nil {
			return
		}
		s.dummy = encoded
	})
	return s.dummy
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	now := time.Now()
	ip := clientIP(r)
	username, nameErr := auth.NormalizeUsername(body.Username)
	userKey := ""
	if nameErr == nil {
		userKey = "user:" + username
	}
	if s.ips.blocked(now, ip) || (userKey != "" && s.users.blocked(now, userKey)) {
		writeRateLimited(w)
		return
	}

	var user store.User
	var err error
	hash := s.dummyHash()
	if nameErr == nil {
		user, err = s.st.UserByUsername(r.Context(), username)
		if err == nil {
			hash = user.PasswordHash
		} else if !errors.Is(err, store.ErrNotFound) {
			s.log.Error("login lookup", "err", err.Error())
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	verified := auth.Verify(body.Password, hash)
	if nameErr != nil || err != nil || !verified {
		s.ips.add(now, ip)
		if userKey != "" {
			s.users.add(now, userKey)
		}
		if s.ips.blocked(now, ip) || (userKey != "" && s.users.blocked(now, userKey)) {
			writeRateLimited(w)
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	if user.Disabled {
		writeError(w, http.StatusForbidden, "disabled")
		return
	}
	if userKey != "" {
		s.users.reset(userKey)
	}
	if err := s.st.DeleteExpiredSessions(r.Context(), now); err != nil {
		s.log.Error("delete expired sessions", "err", err.Error())
	}
	if err := s.issueSession(w, r, user.ID, user.AuthVersion); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		s.log.Error("create session", "err", err.Error())
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, userJSON(user))
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	header := r.Header.Get("Authorization")
	bearerOK := false
	if header != "" {
		if _, status := s.checkBearer(r, header); status == 0 {
			bearerOK = true
		} else if !hasSessionCookie(r) {
			s.writeAuthStatus(w, status)
			return
		}
	}
	if !hasSessionCookie(r) {
		s.clearSession(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var hash string
	if bearerOK {
		c, _ := r.Cookie(sessionCookie)
		hash = auth.HashSecret(c.Value)
	} else {
		p, ok := s.authenticateCookie(w, r, true)
		if !ok {
			return
		}
		hash = p.Session.TokenHash
	}
	if err := s.st.DeleteSession(r.Context(), hash); err != nil {
		s.log.Error("delete session", "err", err.Error())
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	s.clearSession(w)
	w.WriteHeader(http.StatusNoContent)
}

func hasSessionCookie(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	return err == nil && c.Value != ""
}

func (s *server) getSetup(w http.ResponseWriter, r *http.Request) {
	n, err := s.st.CountUsers(r.Context())
	if err != nil {
		s.log.Error("count users", "err", err.Error())
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"needed": n == 0})
}

func (s *server) postSetup(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	ip := clientIP(r)
	if s.ips.blocked(now, ip) {
		writeRateLimited(w)
		return
	}
	s.ips.add(now, ip)
	n, err := s.st.CountUsers(r.Context())
	if err != nil {
		s.log.Error("count users", "err", err.Error())
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if n > 0 {
		writeError(w, http.StatusConflict, "setup_closed")
		return
	}
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	user, err := auth.CreateAccount(r.Context(), s.st, auth.Account{
		Username:    body.Username,
		DisplayName: body.DisplayName,
		Password:    body.Password,
		Locale:      s.opt.DefaultLocale,
		Timezone:    s.opt.DefaultTimezone,
		IsAdmin:     true,
	}, s.passwords, true)
	if s.writeStoreErr(w, r, err) {
		return
	}
	if err := s.issueSession(w, r, user.ID, user.AuthVersion); err != nil {
		s.log.Error("create session", "err", err.Error())
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusCreated, userJSON(user))
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, userJSON(p.User))
}

func (s *server) patchMe(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	var body struct {
		DisplayName *string `json:"display_name"`
		Email       *string `json:"email"`
		Locale      *string `json:"locale"`
		Timezone    *string `json:"timezone"`
		Theme       *string `json:"theme"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	patch, ok := s.profilePatch(w, body.DisplayName, body.Email, body.Locale, body.Timezone, body.Theme)
	if !ok {
		return
	}
	user, err := s.st.UpdateUser(r.Context(), p.User.ID, patch)
	if s.writeStoreErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, userJSON(user))
}

func (s *server) profilePatch(w http.ResponseWriter, display, email, locale, zone, theme *string) (store.UserPatch, bool) {
	var patch store.UserPatch
	if display != nil {
		name, err := auth.NormalizeDisplayName(*display)
		if err != nil {
			writeFieldError(w, "display_name")
			return store.UserPatch{}, false
		}
		patch.DisplayName = &name
	}
	if email != nil {
		addr, err := auth.NormalizeEmail(*email)
		if err != nil {
			writeFieldError(w, "email")
			return store.UserPatch{}, false
		}
		patch.Email = &addr
	}
	if locale != nil {
		value, err := auth.NormalizeLocale(*locale)
		if err != nil {
			writeFieldError(w, "locale")
			return store.UserPatch{}, false
		}
		patch.Locale = &value
	}
	if zone != nil {
		value, err := auth.NormalizeTimezone(*zone)
		if err != nil {
			writeFieldError(w, "timezone")
			return store.UserPatch{}, false
		}
		patch.Timezone = &value
	}
	if theme != nil {
		value, err := auth.NormalizeTheme(*theme)
		if err != nil {
			writeFieldError(w, "theme")
			return store.UserPatch{}, false
		}
		patch.Theme = &value
	}
	return patch, true
}

func (s *server) changePassword(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := auth.CheckPassword(body.New); err != nil {
		writeFieldError(w, "new_password")
		return
	}
	user, err := s.st.UserByUsername(r.Context(), p.User.Username)
	if s.writeStoreErr(w, r, err) {
		return
	}
	if !auth.Verify(body.Current, user.PasswordHash) {
		writeFieldError(w, "current_password")
		return
	}
	hash, err := auth.Hash(body.New, s.passwords)
	if err != nil {
		s.log.Error("hash password", "err", err.Error())
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	keep := ""
	if p.TokenPrefix == "" {
		keep = p.Session.TokenHash
	}
	if err := s.st.ReplacePassword(r.Context(), user.ID, hash, keep); err != nil {
		s.writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type tokenResponse struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Token      string     `json:"token,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

func tokenJSON(tok store.APIToken, secret string) tokenResponse {
	return tokenResponse{
		ID:         tok.ID,
		Name:       tok.Name,
		Prefix:     tok.Prefix,
		Token:      secret,
		CreatedAt:  tok.CreatedAt,
		LastUsedAt: tok.LastUsedAt,
	}
}

func (s *server) listTokens(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	tokens, err := s.st.ListAPITokens(r.Context(), p.User.ID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	out := make([]tokenResponse, 0, len(tokens))
	for _, tok := range tokens {
		out = append(out, tokenJSON(tok, ""))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

func (s *server) createToken(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	name, err := auth.NormalizeTokenName(body.Name)
	if err != nil {
		writeFieldError(w, "name")
		return
	}
	full, prefix, hash, err := auth.NewAPIToken()
	if err != nil {
		s.log.Error("token secret", "err", err.Error())
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	tok, err := s.st.CreateAPIToken(r.Context(), store.NewAPIToken{
		UserID:      p.User.ID,
		Name:        name,
		Prefix:      prefix,
		TokenHash:   hash,
		AuthVersion: p.User.AuthVersion,
	})
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if s.writeStoreErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, tokenJSON(tok, full))
}

func (s *server) revokeToken(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err := s.st.RevokeAPIToken(r.Context(), p.User.ID, id); s.writeStoreErr(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r, false); !ok {
		return
	}
	users, err := s.st.ListUsers(r.Context())
	if s.writeStoreErr(w, r, err) {
		return
	}
	out := make([]userResponse, 0, len(users))
	for _, u := range users {
		out = append(out, userJSON(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r, true); !ok {
		return
	}
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		Locale      string `json:"locale"`
		Timezone    string `json:"timezone"`
		IsAdmin     bool   `json:"is_admin"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	locale := body.Locale
	if locale == "" {
		locale = s.opt.DefaultLocale
	}
	zone := body.Timezone
	if zone == "" {
		zone = s.opt.DefaultTimezone
	}
	user, err := auth.CreateAccount(r.Context(), s.st, auth.Account{
		Username:    body.Username,
		DisplayName: body.DisplayName,
		Email:       body.Email,
		Password:    body.Password,
		Locale:      locale,
		Timezone:    zone,
		IsAdmin:     body.IsAdmin,
	}, s.passwords, false)
	if s.writeStoreErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, userJSON(user))
}

func (s *server) patchUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r, true); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var body struct {
		DisplayName *string `json:"display_name"`
		Email       *string `json:"email"`
		Locale      *string `json:"locale"`
		Timezone    *string `json:"timezone"`
		IsAdmin     *bool   `json:"is_admin"`
		Disabled    *bool   `json:"disabled"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	patch, ok := s.profilePatch(w, body.DisplayName, body.Email, body.Locale, body.Timezone, nil)
	if !ok {
		return
	}
	patch.IsAdmin = body.IsAdmin
	patch.Disabled = body.Disabled
	user, err := s.st.UpdateUser(r.Context(), id, patch)
	if s.writeStoreErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, userJSON(user))
}

func (s *server) deleteUser(w http.ResponseWriter, r *http.Request) {
	p, ok := s.requireAdmin(w, r, true)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if s.writeStoreErr(w, r, s.st.DeleteUser(r.Context(), actorOf(p), id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) requireAdmin(w http.ResponseWriter, r *http.Request, mutate bool) (principal, bool) {
	p, ok := s.authenticate(w, r, mutate)
	if !ok {
		return principal{}, false
	}
	if !p.User.IsAdmin {
		writeError(w, http.StatusForbidden, "forbidden")
		return principal{}, false
	}
	return p, true
}

func (s *server) catalog(w http.ResponseWriter, r *http.Request) {
	body, err := locales.JSON(r.PathValue("locale"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
