-- 001_init.sql — initial schema (idempotent).

CREATE TABLE IF NOT EXISTS users (
    id         INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS decks (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users (id),
    title      TEXT    NOT NULL,
    language   TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_decks_user ON decks (user_id);

CREATE TABLE IF NOT EXISTS cards (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id        INTEGER NOT NULL REFERENCES users (id),
    deck_id        INTEGER NOT NULL REFERENCES decks (id) ON DELETE CASCADE,
    word           TEXT    NOT NULL,
    word_norm      TEXT    NOT NULL,
    translation    TEXT    NOT NULL,
    example        TEXT    NOT NULL DEFAULT '',
    note           TEXT    NOT NULL DEFAULT '',
    status         TEXT    NOT NULL,
    box            INTEGER NOT NULL,
    next_review_at TEXT    NOT NULL,
    created_at     TEXT    NOT NULL,
    updated_at     TEXT    NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_cards_deck_word_norm ON cards (deck_id, word_norm);
CREATE INDEX IF NOT EXISTS idx_cards_user_next_review ON cards (user_id, next_review_at);
CREATE INDEX IF NOT EXISTS idx_cards_deck ON cards (deck_id);

CREATE TABLE IF NOT EXISTS reviews (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id),
    card_id     INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    result      TEXT    NOT NULL,
    mode        TEXT    NOT NULL,
    direction   TEXT    NOT NULL,
    response_ms INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT    NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_reviews_user_created ON reviews (user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_reviews_card ON reviews (card_id);

CREATE TABLE IF NOT EXISTS translation_cache (
    from_lang   TEXT NOT NULL,
    to_lang     TEXT NOT NULL,
    source_text TEXT NOT NULL,
    result_text TEXT NOT NULL,
    provider    TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    PRIMARY KEY (from_lang, to_lang, source_text)
);
