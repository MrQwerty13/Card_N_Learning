package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// CacheRepo implements port.TranslationCache.
type CacheRepo struct {
	db *sql.DB
}

// NewCacheRepo creates a CacheRepo.
func NewCacheRepo(db *sql.DB) *CacheRepo {
	return &CacheRepo{db: db}
}

// Get returns a cached translation for the (from, to, normalized text) key.
func (r *CacheRepo) Get(ctx context.Context, from, to domain.Language, normalizedText string) (string, bool, error) {
	var result string
	err := r.db.QueryRowContext(ctx, `
		SELECT result_text FROM translation_cache
		WHERE from_lang = ? AND to_lang = ? AND source_text = ?`,
		string(from), string(to), normalizedText).Scan(&result)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, mapErr(err)
	}
	return result, true, nil
}

// Put stores a translation in the cache (replacing any previous entry).
func (r *CacheRepo) Put(ctx context.Context, from, to domain.Language, normalizedText, result, provider string, createdAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO translation_cache
			(from_lang, to_lang, source_text, result_text, provider, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		string(from), string(to), normalizedText, result, provider, formatTime(createdAt))
	return mapErr(err)
}
