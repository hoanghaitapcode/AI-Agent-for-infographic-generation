// Package identity is the handoff between TV1 authentication and feature APIs.
package identity

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
)

type userKey struct{}

// WithUserID must only be called after authentication has verified an active
// public.users account. Never populate it directly from request input.
func WithUserID(ctx context.Context, id pgtype.UUID) context.Context {
	return context.WithValue(ctx, userKey{}, id)
}

func UserID(ctx context.Context) (pgtype.UUID, bool) {
	id, ok := ctx.Value(userKey{}).(pgtype.UUID)
	return id, ok && id.Valid && id.Bytes != [16]byte{}
}
