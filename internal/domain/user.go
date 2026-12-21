package domain

import "time"

// User is an account authenticated via Yandex OAuth (the only provider).
type User struct {
	ID          int64
	YandexID    string
	Login       string
	DisplayName string
	Email       string
	CreatedAt   time.Time
	LastLoginAt time.Time
}

// Session is a server-side login session. TokenHash is the SHA-256 of the
// opaque cookie value — the raw token exists only in the user's browser.
type Session struct {
	TokenHash string
	UserID    int64
	CreatedAt time.Time
	ExpiresAt time.Time
}
