package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/anpoltanov/nook/internal/store"
)

// FieldError is a rejected input. Field is a JSON name the client can show.
type FieldError struct {
	Field string
}

func (e *FieldError) Error() string {
	if e == nil {
		return "validation"
	}
	return e.Field
}

func field(name string) error {
	return &FieldError{Field: name}
}

// Account is the input for creating a user, before hashing.
type Account struct {
	Username    string
	DisplayName string
	Email       string
	Password    string
	Locale      string
	Timezone    string
	Theme       string
	IsAdmin     bool
}

// NormalizeUsername lowercases a login name and checks its shape.
func NormalizeUsername(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) < 1 || len(s) > 32 {
		return "", field("username")
	}
	for i, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-'
		if i == 0 && (r < 'a' || r > 'z') {
			ok = false
		}
		if !ok {
			return "", field("username")
		}
	}
	return s, nil
}

// CheckPassword accepts 10 to 128 characters. The upper bound keeps hashing cheap.
func CheckPassword(password string) error {
	n := 0
	for _, r := range password {
		if r == 0 || unicode.IsControl(r) {
			return field("password")
		}
		n++
	}
	if n < 10 || n > 128 {
		return field("password")
	}
	return nil
}

// NormalizeDisplayName trims a name shown on the board.
func NormalizeDisplayName(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	n := 0
	for _, r := range s {
		if r == 0 || unicode.IsControl(r) {
			return "", field("display_name")
		}
		n++
	}
	if n < 1 || n > 80 {
		return "", field("display_name")
	}
	return s, nil
}

// NormalizeEmail accepts an empty address. A non-empty one must be a single address.
func NormalizeEmail(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > 254 {
		return "", field("email")
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || !strings.Contains(s, ".") {
		return "", field("email")
	}
	return strings.ToLower(s), nil
}

// NormalizeLocale accepts en and ru.
func NormalizeLocale(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "en":
		return "en", nil
	case "ru":
		return "ru", nil
	default:
		return "", field("locale")
	}
}

// NormalizeTheme accepts light, dark, and auto.
func NormalizeTheme(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "light", "dark", "auto":
		return strings.ToLower(strings.TrimSpace(raw)), nil
	default:
		return "", field("theme")
	}
}

// NormalizeTimezone accepts an IANA name.
func NormalizeTimezone(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", field("timezone")
	}
	if _, err := time.LoadLocation(s); err != nil {
		return "", field("timezone")
	}
	return s, nil
}

// NormalizeTokenName is the label stored next to an API token.
func NormalizeTokenName(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	n := 0
	for _, r := range s {
		if r == 0 || unicode.IsControl(r) {
			return "", field("name")
		}
		n++
	}
	if n < 1 || n > 80 {
		return "", field("name")
	}
	return s, nil
}

// CreateAccount validates, hashes the password, and inserts the user.
// When first is set, the insert happens only if the instance has no users yet.
func CreateAccount(ctx context.Context, st store.Store, in Account, p Params, first bool) (store.User, error) {
	username, err := NormalizeUsername(in.Username)
	if err != nil {
		return store.User{}, err
	}
	display := in.DisplayName
	if strings.TrimSpace(display) == "" {
		display = username
	}
	display, err = NormalizeDisplayName(display)
	if err != nil {
		return store.User{}, err
	}
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return store.User{}, err
	}
	if err := CheckPassword(in.Password); err != nil {
		return store.User{}, err
	}
	locale := in.Locale
	if locale == "" {
		locale = "en"
	}
	locale, err = NormalizeLocale(locale)
	if err != nil {
		return store.User{}, err
	}
	zone := in.Timezone
	if zone == "" {
		zone = "UTC"
	}
	zone, err = NormalizeTimezone(zone)
	if err != nil {
		return store.User{}, err
	}
	theme := in.Theme
	if theme == "" {
		theme = "auto"
	}
	theme, err = NormalizeTheme(theme)
	if err != nil {
		return store.User{}, err
	}
	hash, err := Hash(in.Password, p)
	if err != nil {
		return store.User{}, err
	}
	nu := store.NewUser{
		Username:     username,
		DisplayName:  display,
		Email:        email,
		PasswordHash: hash,
		Locale:       locale,
		Timezone:     zone,
		Theme:        theme,
		IsAdmin:      in.IsAdmin,
	}
	if first {
		return st.CreateFirstUser(ctx, nu)
	}
	return st.CreateUser(ctx, nu)
}

// BootstrapInput is the first-admin environment. Empty means "do nothing".
type BootstrapInput struct {
	Username    string
	Password    string
	DisplayName string
	Locale      string
	Timezone    string
}

// Bootstrap creates the admin when the database has no users.
// It returns created=false when there is nothing to do, including when a user
// already exists. A half-set username or password is an error.
func Bootstrap(ctx context.Context, st store.Store, in BootstrapInput) (bool, error) {
	username := strings.TrimSpace(in.Username)
	password := in.Password
	display := strings.TrimSpace(in.DisplayName)
	if username == "" && password == "" && display == "" {
		return false, nil
	}
	if username == "" {
		return false, errors.New("NOOK_BOOTSTRAP_USERNAME is required when a bootstrap password or display name is set")
	}
	if password == "" {
		return false, errors.New("NOOK_BOOTSTRAP_PASSWORD is required when NOOK_BOOTSTRAP_USERNAME is set")
	}
	n, err := st.CountUsers(ctx)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	_, err = CreateAccount(ctx, st, Account{
		Username:    username,
		DisplayName: display,
		Password:    password,
		Locale:      in.Locale,
		Timezone:    in.Timezone,
		IsAdmin:     true,
	}, Recommended(), true)
	if errors.Is(err, store.ErrConflict) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
