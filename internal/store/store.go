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
	// DeleteUser removes an account. The founding admin cannot be removed.
	// Cards and audit rows they created are kept and attributed to actor.
	DeleteUser(ctx context.Context, actor Actor, id int64) error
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

	CreateBoard(ctx context.Context, actor Actor, title string) (Board, error)
	ListBoards(ctx context.Context, userID int64) ([]Board, error)
	LoadBoard(ctx context.Context, boardID, userID int64) (BoardView, error)
	// BoardAccess is the caller's role and the board version. Missing membership
	// is ErrNotFound, including when the board does not exist.
	BoardAccess(ctx context.Context, boardID, userID int64) (role string, version int64, err error)
	Members(ctx context.Context, boardID, userID int64) ([]Member, error)
	UpdateBoard(ctx context.Context, actor Actor, boardID int64, title string) (Board, error)

	AddMember(ctx context.Context, actor Actor, boardID int64, username, role string) (Member, int64, error)
	UpdateMember(ctx context.Context, actor Actor, boardID, userID int64, role string) (Member, int64, error)
	RemoveMember(ctx context.Context, actor Actor, boardID, userID int64) (int64, error)

	AddColumn(ctx context.Context, actor Actor, boardID int64, title string) (Column, int64, error)
	RenameColumn(ctx context.Context, actor Actor, columnID int64, title string) (Column, int64, error)
	MoveColumn(ctx context.Context, actor Actor, columnID int64, beforeID *int64) (boardID, version int64, err error)
	RemoveColumn(ctx context.Context, actor Actor, columnID int64, targetID *int64) (boardID, version int64, err error)

	CreateCard(ctx context.Context, actor Actor, in NewCard) (Card, int64, error)
	UpdateCard(ctx context.Context, actor Actor, cardID int64, patch CardPatch) (Card, int64, error)
	MoveCard(ctx context.Context, actor Actor, cardID, listID int64, beforeID *int64, version int64) (Card, int64, error)
	// LinkCard sets or clears the epic parent. parentID nil or 0 clears it.
	// A token may do it. The parent must be an epic. The child cannot be one.
	LinkCard(ctx context.Context, actor Actor, cardID int64, parentID *int64) (Card, int64, error)

	// ArchiveCard hides or restores a card. Editors and owners may do it.
	// A token may not.
	ArchiveCard(ctx context.Context, actor Actor, cardID int64, archived bool) (Card, int64, error)
	// DeleteCard removes a card. Owners and the instance admin may do it.
	// A token may not.
	DeleteCard(ctx context.Context, actor Actor, cardID int64) (boardID, version int64, err error)
	// ArchiveBoard hides or restores a board. The owner and the instance admin may do it.
	// A token may not.
	ArchiveBoard(ctx context.Context, actor Actor, boardID int64, archived bool) (int64, error)
	// DeleteBoard removes a board and its cards. The owner and the instance admin may do it.
	// A token may not.
	DeleteBoard(ctx context.Context, actor Actor, boardID int64) error

	// CreateTag adds a tag on a board. Editors and owners may do it, including with a token.
	CreateTag(ctx context.Context, actor Actor, boardID int64, name, color string) (Tag, int64, error)
	// UpdateTag renames or recolors a tag. A token may do it.
	UpdateTag(ctx context.Context, actor Actor, tagID int64, name, color *string) (Tag, int64, error)
	// DeleteTag removes a tag from the board and from every card. A token may not.
	DeleteTag(ctx context.Context, actor Actor, tagID int64) (boardID, version int64, err error)

	// CreateChecklist adds a list on a card. Editors and owners may do it, including with a token.
	CreateChecklist(ctx context.Context, actor Actor, cardID int64, title string) (Checklist, int64, error)
	// UpdateChecklist renames a list. A token may do it.
	UpdateChecklist(ctx context.Context, actor Actor, checklistID int64, title string) (Checklist, int64, error)
	// DeleteChecklist removes a list and its items. A token may not.
	DeleteChecklist(ctx context.Context, actor Actor, checklistID int64) (boardID, version int64, err error)
	// CreateChecklistItem appends an item. Editors and owners may do it, including with a token.
	CreateChecklistItem(ctx context.Context, actor Actor, checklistID int64, title string) (ChecklistItem, int64, error)
	// UpdateChecklistItem renames an item or ticks it. A commenter may tick. A token may rename or tick.
	UpdateChecklistItem(ctx context.Context, actor Actor, itemID int64, title *string, done *bool) (ChecklistItem, int64, error)
	// DeleteChecklistItem removes an item. A token may not.
	DeleteChecklistItem(ctx context.Context, actor Actor, itemID int64) (boardID, version int64, err error)

	// ListComments returns the comments on a card, newest first. Any member may read them.
	ListComments(ctx context.Context, userID, cardID int64) ([]Comment, error)
	// CreateComment adds a comment. Commenters, editors, and owners may do it, including with a token.
	CreateComment(ctx context.Context, actor Actor, cardID int64, body string) (Comment, int64, error)
	// UpdateComment edits a comment. The author may do it, including with a token.
	UpdateComment(ctx context.Context, actor Actor, commentID int64, body string) (Comment, int64, error)
	// DeleteComment removes a comment. The author or the board owner may do it. A token may not.
	DeleteComment(ctx context.Context, actor Actor, commentID int64) (boardID, version int64, err error)
	// SearchBoard returns card ids on one board whose title, description, or comments match.
	// ё and е are the same letter in the index. The caller must be a member.
	SearchBoard(ctx context.Context, userID, boardID int64, query string) ([]int64, error)

	// CreateField adds a custom field on a board. Editors and owners may do it, including with a token.
	CreateField(ctx context.Context, actor Actor, boardID int64, name, kind string, options []string) (FieldDef, int64, error)
	// UpdateField renames a field or replaces select options. A token may do it.
	UpdateField(ctx context.Context, actor Actor, fieldID int64, name *string, options []string) (FieldDef, int64, error)
	// DeleteField removes a definition and its values. A token may not.
	DeleteField(ctx context.Context, actor Actor, fieldID int64) (boardID, version int64, err error)
}
