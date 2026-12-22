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

// Tag is a label on one board. Color is a pastel from TagPalette.
type Tag struct {
	ID      int64
	BoardID int64
	Name    string
	Color   string
}

// TagPalette is the only set of fills a tag may use. Each is light enough
// that dark text stays readable, including on a dark board.
var TagPalette = []string{
	"#c4b5fd",
	"#f5b5a8",
	"#9ed9b4",
	"#efd27a",
	"#9ec9f2",
	"#efb3dc",
	"#8fd9d2",
	"#f0c48a",
}

// AllowedTagColor reports whether color is one of the pastel fills.
func AllowedTagColor(color string) bool {
	for _, item := range TagPalette {
		if item == color {
			return true
		}
	}
	return false
}

// Card is one card. DueOn is a calendar day, YYYY-MM-DD, or empty.
// Done changes only through UpdateCard, never because the card moved.
// Tags is empty when the card has none. It is never nil after a store read.
type Card struct {
	ID         int64
	BoardID    int64
	ListID     int64
	Title      string
	BodyMD     string
	Done       bool
	DueOn      string
	Position   string
	Version    int64
	CreatedBy  int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Tags       []Tag
	Checklists []Checklist
}

// Checklist is one list on a card. Items is empty when the list has none.
type Checklist struct {
	ID       int64
	CardID   int64
	BoardID  int64
	Title    string
	Position string
	Items    []ChecklistItem
}

// Comment is one note on a card. Body is the Markdown the author typed.
// ExternalRef is empty until an import copies a comment. The text is stored as written.
type Comment struct {
	ID          int64
	CardID      int64
	BoardID     int64
	UserID      int64
	Username    string
	DisplayName string
	Body        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ExternalRef string
}

// ChecklistItem is one line. Done is independent of the card's done flag.
type ChecklistItem struct {
	ID       int64
	BoardID  int64
	Title    string
	Done     bool
	Position string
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
	Tags          []Tag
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
	TagIDs  []int64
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
	// TagsSet replaces the card's tags with TagIDs. An empty slice clears them.
	TagsSet bool
	TagIDs  []int64
}
