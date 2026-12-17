package domain

import (
	"context"
	"time"
)

// Target is a user with a linked chat.
type Target struct{ Owner, Chat string }

// Repository is the persistence port of the Telegram context.
type Repository interface {
	// SaveCode stores a fresh link code for the user, replacing any earlier one.
	SaveCode(ctx context.Context, owner, code string, expires time.Time) error
	Linked(ctx context.Context, owner string) (bool, error)
	Unlink(ctx context.Context, owner string) error
	// OwnerOfChat returns the user linked to a chat.
	OwnerOfChat(ctx context.Context, chat string) (owner string, found bool, err error)
	// ClaimCode links the chat to the user holding a valid, unexpired code and
	// consumes the code. The chat is detached from any other user.
	ClaimCode(ctx context.Context, code, chat string, now time.Time) (owner string, ok bool, err error)

	// LogTx remembers a transaction created by the bot so it can be undone.
	LogTx(ctx context.Context, owner, txID string) error
	// PopTx forgets and returns the bot's latest transaction.
	PopTx(ctx context.Context, owner string) (txID string, ok bool, err error)

	Targets(ctx context.Context) ([]Target, error)
	ReminderSent(ctx context.Context, owner, day string) bool
	MarkReminderSent(ctx context.Context, owner, day string) error
}
