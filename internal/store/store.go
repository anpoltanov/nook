// Package store is the persistence boundary.
// HTTP handlers, MCP, and notifications call this interface.
// SQLite is the only implementation that ships.
package store

import "context"

// Store is the small surface the server needs before any product tables exist.
// Later methods (LoadBoard, MoveCard, Search, and the rest) land here as the
// features do. SQL stays behind the implementation.
type Store interface {
	Ping(ctx context.Context) error
	Close() error
}
