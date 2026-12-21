// Package port defines the interfaces the core logic depends on.
// Adapters (sqlite, translate, httpapi) implement them.
package port

import (
	"context"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// Clock abstracts the current time so scheduling logic is testable.
type Clock interface {
	Now() time.Time
}

// SystemClock is the production Clock backed by the wall clock.
type SystemClock struct{}

// Now returns the current UTC time.
func (SystemClock) Now() time.Time { return time.Now().UTC() }

// UserRepository manages user records.
type UserRepository interface {
	// EnsureLocalUser creates the local user row if it does not exist yet.
	// Kept for tests that seed the legacy single-user row.
	EnsureLocalUser(ctx context.Context, id int64, now time.Time) error
	// GetByYandexID returns the user bound to the Yandex subject id.
	GetByYandexID(ctx context.Context, yandexID string) (domain.User, error)
	// GetByID returns the user by primary key.
	GetByID(ctx context.Context, id int64) (domain.User, error)
	// UpsertOAuth binds a Yandex profile to a user: re-login updates the
	// stored profile, the first login claims the legacy local user (id 1,
	// data that existed before authentication), any later distinct profile
	// creates a new user.
	UpsertOAuth(ctx context.Context, p OAuthProfile, now time.Time) (domain.User, error)
}

// SessionRepository stores login sessions keyed by token hash.
type SessionRepository interface {
	Create(ctx context.Context, s domain.Session) error
	Get(ctx context.Context, tokenHash string) (domain.Session, error)
	Delete(ctx context.Context, tokenHash string) error
	// DeleteExpired removes sessions whose expiry has passed.
	DeleteExpired(ctx context.Context, now time.Time) error
}

// OAuthProfile is the identity a provider reports about the logged-in user.
type OAuthProfile struct {
	ID          string // provider's immutable subject id
	Login       string
	DisplayName string
	Email       string
}

// OAuthProvider abstracts the external identity provider (Yandex in prod).
type OAuthProvider interface {
	// AuthURL returns the browser redirect URL for the authorization step.
	AuthURL(state, redirectURI string) string
	// Exchange trades the authorization code for an access token.
	Exchange(ctx context.Context, code, redirectURI string) (string, error)
	// Profile fetches the identity for an access token.
	Profile(ctx context.Context, accessToken string) (OAuthProfile, error)
}

// DeckRepository stores decks scoped to a user.
type DeckRepository interface {
	Create(ctx context.Context, deck *domain.Deck) error
	Get(ctx context.Context, userID, deckID int64) (domain.Deck, error)
	// List returns all decks of the user with card and due counters.
	List(ctx context.Context, userID int64, now time.Time) ([]domain.DeckWithCounts, error)
	Update(ctx context.Context, userID, deckID int64, upd domain.DeckUpdate, updatedAt time.Time) error
	Delete(ctx context.Context, userID, deckID int64) error
}

// CardRepository stores vocabulary cards scoped to a user.
type CardRepository interface {
	Create(ctx context.Context, card *domain.Card) error
	// CreateBatch inserts many cards atomically (single transaction).
	CreateBatch(ctx context.Context, cards []domain.Card) error
	Get(ctx context.Context, userID, cardID int64) (domain.Card, error)
	// ListByDeck returns cards of a deck; query filters word/translation
	// (case-insensitive substring), empty query returns everything.
	ListByDeck(ctx context.Context, userID, deckID int64, query string) ([]domain.Card, error)
	// ListAll returns every card of the user (export, statistics).
	ListAll(ctx context.Context, userID int64) ([]domain.Card, error)
	// Due returns cards with next_review_at <= now, most overdue first.
	// Empty deckIDs means all decks. limit <= 0 means no limit.
	Due(ctx context.Context, userID int64, deckIDs []int64, now time.Time, limit int) ([]domain.Card, error)
	// CountWord reports whether a normalized word already exists in the deck.
	CountWord(ctx context.Context, userID, deckID int64, normalizedWord string) (int, error)
	Update(ctx context.Context, userID, cardID int64, upd domain.CardUpdate, updatedAt time.Time) error
	// UpdateSchedule applies the result of a review (box, status, next date).
	UpdateSchedule(ctx context.Context, userID, cardID int64, s domain.Schedule, updatedAt time.Time) error
	Delete(ctx context.Context, userID, cardID int64) error
	// DeleteByDeck removes all cards of a deck (used when a deck is deleted).
	DeleteByDeck(ctx context.Context, userID, deckID int64) error
}

// ReviewRepository stores answer history.
type ReviewRepository interface {
	Add(ctx context.Context, review *domain.Review) error
	AddBatch(ctx context.Context, reviews []domain.Review) error
	// Totals returns the lifetime review count and the number of correct
	// answers for the user.
	Totals(ctx context.Context, userID int64) (total, correct int, err error)
	// Since returns reviews created at or after the given instant,
	// ordered chronologically (used for daily activity statistics).
	Since(ctx context.Context, userID int64, since time.Time) ([]domain.Review, error)
}

// TranslationCache is a persistent cache of provider translations.
type TranslationCache interface {
	// Get returns the cached result for the normalized key.
	Get(ctx context.Context, from, to domain.Language, normalizedText string) (string, bool, error)
	Put(ctx context.Context, from, to domain.Language, normalizedText, result, provider string, createdAt time.Time) error
}

// Translation is a provider's answer.
type Translation struct {
	Text     string
	Provider string
}

// Translator translates text between languages. Implementations must not
// leak anything but the text and the language codes to the provider.
type Translator interface {
	Translate(ctx context.Context, text string, from, to domain.Language) (Translation, error)
}
