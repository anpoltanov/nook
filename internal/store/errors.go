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
)
