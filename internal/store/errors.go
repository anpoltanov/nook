package store

import "errors"

var (
	// ErrNotFound is a missing row, or a board the caller is not a member of.
	ErrNotFound = errors.New("not found")
	// ErrConflict is a uniqueness clash or a stale write.
	ErrConflict = errors.New("conflict")
	// ErrDisabled is a user who cannot sign in.
	ErrDisabled = errors.New("disabled")
	// ErrLastAdmin is a change that would leave the instance with no active admin.
	ErrLastAdmin = errors.New("last admin")
	// ErrFirstAdmin is a change to the founding account: it stays an admin and stays enabled.
	ErrFirstAdmin = errors.New("first admin")
	// ErrForbidden is a member without the role the action needs.
	ErrForbidden = errors.New("forbidden")
	// ErrLastColumn is an attempt to remove the only column on a board.
	ErrLastColumn = errors.New("last column")
	// ErrLastOwner is a change that would leave a board with no owner.
	ErrLastOwner = errors.New("last owner")
	// ErrValidation is a rejected field, such as a tag color outside the palette.
	ErrValidation = errors.New("validation")
)

// TargetRequiredError means a column still has cards and the caller did not
// name the column that should receive them.
type TargetRequiredError struct {
	Cards int
}

func (e *TargetRequiredError) Error() string {
	return "target column required"
}

func (e *TargetRequiredError) Unwrap() error {
	return ErrConflict
}
