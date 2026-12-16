// Package store is the persistence boundary.
// HTTP handlers call this interface. SQLite is the only implementation that ships.
// SQL stays in the sqlite package.
package store

import (
	"context"
	"time"
)

// User is an account. PasswordHash is set only by UserByUsername, for the
// login check. Other reads leave it empty so it is not sitting on a session.
type User struct {
	ID           int64
	Username     string
	DisplayName  string
	Email        string
	PasswordHash string
	Locale       string
	Timezone     string
	Theme        string
	IsAdmin      bool
	Disabled     bool
	// AuthVersion increases when the password changes. Session and token
	// inserts must carry the version they authenticated against.
	AuthVersion int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewUser is the input for creating an account. The password is already hashed.
type NewUser struct {
	Username     string
	DisplayName  string
	Email        string
	PasswordHash string
	Locale       string
	Timezone     string
	Theme        string
	IsAdmin      bool
}

// UserPatch updates the fields that are non-nil.
type UserPatch struct {
	DisplayName *string
	Email       *string
	Locale      *string
	Timezone    *string
	Theme       *string
	IsAdmin     *bool
	Disabled    *bool
}

// Session is a browser login. The cookie holds the secret; the database holds
// only TokenHash.
type Session struct {
	TokenHash  string
	UserID     int64
	CSRF       string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
}

// NewSession is the input for CreateSession.
type NewSession struct {
	TokenHash   string
	UserID      int64
	CSRF        string
	ExpiresAt   time.Time
	AuthVersion int64
}

// APIToken is a bearer credential for one user. The secret is not stored.
type APIToken struct {
	ID         int64
	UserID     int64
	Name       string
	Prefix     string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// NewAPIToken is the input for CreateAPIToken. TokenHash is the hash of the secret.
type NewAPIToken struct {
	UserID      int64
	Name        string
	Prefix      string
	TokenHash   string
	AuthVersion int64
}

// Store is the persistence surface. Product methods are added as features land.
type Store interface {
	Ping(ctx context.Context) error
	Close() error

	CreateUser(ctx context.Context, in NewUser) (User, error)
	// CreateFirstUser inserts in only when the users table is empty.
	CreateFirstUser(ctx context.Context, in NewUser) (User, error)
	UserByID(ctx context.Context, id int64) (User, error)
	// UserByUsername includes PasswordHash.
	UserByUsername(ctx context.Context, username string) (User, error)
	CountUsers(ctx context.Context) (int, error)
	ListUsers(ctx context.Context) ([]User, error)
	UpdateUser(ctx context.Context, id int64, patch UserPatch) (User, error)
	SetPasswordHash(ctx context.Context, id int64, hash string) error
	// ReplacePassword sets the hash, revokes every API token, and deletes every
	// session except keepSessionHash. An empty keepSessionHash deletes them all.
	ReplacePassword(ctx context.Context, userID int64, hash, keepSessionHash string) error

	CreateSession(ctx context.Context, in NewSession) error
	LookupSession(ctx context.Context, tokenHash string) (Session, User, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	TouchSession(ctx context.Context, tokenHash string, seen, expires time.Time) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) error

	CreateAPIToken(ctx context.Context, in NewAPIToken) (APIToken, error)
	ListAPITokens(ctx context.Context, userID int64) ([]APIToken, error)
	LookupAPIToken(ctx context.Context, tokenHash string) (APIToken, User, error)
	RevokeAPIToken(ctx context.Context, userID, id int64) error
	TouchAPIToken(ctx context.Context, id int64, seen time.Time) error
}
