package store

import "time"

// Actor is the user performing a write. TokenPrefix is empty for a cookie session.
// A non-empty prefix is written to the audit log with the change.
// IsAdmin lets the instance admin archive or delete a board they are not a member of.
type Actor struct {
	UserID      int64
	TokenPrefix string
	IsAdmin     bool
}

// Board is a board the caller belongs to.
type Board struct {
	ID       int64
	Title    string
	Version  int64
	Role     string
	Archived bool
}

// Member is a user on a board.
type Member struct {
	UserID      int64
	Username    string
	DisplayName string
	Role        string
}

// Column is a list. Cards are filled by LoadBoard.
type Column struct {
	ID       int64
	BoardID  int64
	Title    string
	Position string
	Cards    []Card
}

// Card is one card. DueOn is a calendar day, YYYY-MM-DD, or empty.
// Done changes only through UpdateCard, never because the card moved.
type Card struct {
	ID        int64
	BoardID   int64
	ListID    int64
	Title     string
	BodyMD    string
	Done      bool
	DueOn     string
	Position  string
	Version   int64
	CreatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// BoardView is the snapshot the board page loads.
// ArchivedCards are hidden from the columns until they are restored.
type BoardView struct {
	ID            int64
	Title         string
	Version       int64
	Role          string
	Archived      bool
	Members       []Member
	Columns       []Column
	ArchivedCards []Card
}

// NewCard is the input for CreateCard. DueOn empty means no due date.
// The card is appended to the column.
type NewCard struct {
	BoardID int64
	ListID  int64
	Title   string
	BodyMD  string
	Done    bool
	DueOn   string
}

// CardPatch is an explicit edit. Version is the version the caller read.
// A mismatch is ErrConflict. DueSet with an empty DueOn clears the date.
type CardPatch struct {
	Title   *string
	BodyMD  *string
	Done    *bool
	DueSet  bool
	DueOn   string
	Version int64
}
