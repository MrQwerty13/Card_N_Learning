package domain

import "time"

// User is an account with a login and a password hash (the password
// itself never leaves the auth layer).
type User struct {
	ID          int64
	Login       string
	CreatedAt   time.Time
	LastLoginAt time.Time
	// PasswordHash is the stored PBKDF2 hash; API responses never include
	// it (handlers build their own user DTOs).
	PasswordHash string
}

// Session is a server-side login session. TokenHash is the SHA-256 of the
// opaque cookie value — the raw token exists only in the user's browser.
type Session struct {
	TokenHash string
	UserID    int64
	CreatedAt time.Time
	ExpiresAt time.Time
}
