// Package auth holds the primitives of authentication: how the current
// user travels through the request context and how session tokens are
// generated and hashed. Route protection lives in the HTTP adapter.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

type ctxKey int

const userKey ctxKey = iota

// WithUser attaches the authenticated user id to the context.
func WithUser(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, userKey, id)
}

// UserFrom reports the authenticated user id, if any.
func UserFrom(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userKey).(int64)
	return id, ok
}

// CurrentUser returns the authenticated user id (0 when unauthenticated).
// Handlers reach it only behind the session middleware.
func CurrentUser(ctx context.Context) int64 {
	id, _ := UserFrom(ctx)
	return id
}

// NewToken returns a fresh opaque session token and its SHA-256 hash.
// Only the hash is stored server-side; the raw token lives in the cookie.
func NewToken() (raw, hash string) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("auth: crypto/rand failed: " + err.Error())
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashToken(raw)
}

// HashToken derives the storage hash of a raw session token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
