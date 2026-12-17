package domain

import "context"

// Repository is the persistence port of the Preferences context.
type Repository interface {
	// Load returns the stored settings of a scope; exists is false when
	// nothing was saved yet. Unreadable data is treated as empty.
	Load(ctx context.Context, owner, scope string) (s Settings, exists bool, err error)
	Save(ctx context.Context, owner, scope string, s Settings) error
}
