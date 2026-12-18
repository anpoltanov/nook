package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/anpoltanov/nook/internal/auth"
	"github.com/anpoltanov/nook/internal/store"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeRateLimited(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	writeError(w, http.StatusTooManyRequests, "rate_limited")
}

func writeFieldError(w http.ResponseWriter, field string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "validation", "field": field})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "validation")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "validation")
		return false
	}
	return true
}

func (s *server) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	var target *store.TargetRequiredError
	var fe *auth.FieldError
	switch {
	case errors.As(err, &target):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "target_required", "cards": target.Cards})
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrLastAdmin):
		writeError(w, http.StatusConflict, "last_admin")
	case errors.Is(err, store.ErrFirstAdmin):
		writeError(w, http.StatusConflict, "first_admin")
	case errors.Is(err, store.ErrLastOwner):
		writeError(w, http.StatusConflict, "last_owner")
	case errors.Is(err, store.ErrLastColumn):
		writeError(w, http.StatusConflict, "last_column")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, store.ErrDisabled):
		writeError(w, http.StatusForbidden, "disabled")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict")
	case errors.Is(err, store.ErrValidation):
		writeError(w, http.StatusBadRequest, "validation")
	case errors.As(err, &fe):
		writeFieldError(w, fe.Field)
	default:
		s.log.Error("request failed", "err", err.Error(), "path", r.URL.Path)
		writeError(w, http.StatusInternalServerError, "internal")
	}
	return true
}

type userResponse struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Locale      string    `json:"locale"`
	Timezone    string    `json:"timezone"`
	Theme       string    `json:"theme"`
	IsAdmin     bool      `json:"is_admin"`
	Disabled    bool      `json:"disabled"`
	CreatedAt   time.Time `json:"created_at"`
}

func userJSON(u store.User) userResponse {
	return userResponse{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Email:       u.Email,
		Locale:      u.Locale,
		Timezone:    u.Timezone,
		Theme:       u.Theme,
		IsAdmin:     u.IsAdmin,
		Disabled:    u.Disabled,
		CreatedAt:   u.CreatedAt,
	}
}
