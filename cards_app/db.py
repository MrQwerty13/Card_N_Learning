import sqlite3
from contextlib import closing

from flask import current_app, g

# Все времена хранятся в миллисекундах Unix (как Date.now() в JS).
SCHEMA = """
CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    provider      TEXT    NOT NULL,            -- 'dev' | 'yandex' | 'vk'
    provider_uid  TEXT    NOT NULL,
    name          TEXT    NOT NULL DEFAULT '',
    paid_until    INTEGER NOT NULL DEFAULT 0,  -- PRO активен, пока paid_until > now
    trial_used_at INTEGER NOT NULL DEFAULT 0,  -- 0 = триал не выдавался
    banner_views  INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL,
    UNIQUE(provider, provider_uid)
);
CREATE TABLE IF NOT EXISTS trial_devices (
    device_id  TEXT PRIMARY KEY,
    claimed_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS folders (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    lang_front TEXT NOT NULL DEFAULT '',       -- язык озвучки ('' = без озвучки)
    lang_back  TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS cards (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    folder_id INTEGER NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
    front     TEXT NOT NULL,
    back      TEXT NOT NULL,
    learned   INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS results (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder_id  INTEGER NOT NULL,
    mode       TEXT    NOT NULL,               -- test | sprint | dict | asm
    total_ms   INTEGER NOT NULL,
    avg_ms     INTEGER NOT NULL,
    ok         INTEGER NOT NULL,
    questions  INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_results_mode ON results(mode);
CREATE INDEX IF NOT EXISTS idx_cards_folder ON cards(folder_id);
-- ВРЕМЕННЫЕ аккаунты с паролем до OAuth (tasks/05). Пароль — только хеш.
CREATE TABLE IF NOT EXISTS password_logins (
    login         TEXT PRIMARY KEY,
    password_hash TEXT NOT NULL              -- pbkdf2: pbkdf2$<salt>$<hex>
);
"""


def connect(app):
    conn = sqlite3.connect(app.config["DB_PATH"], timeout=5)
    conn.row_factory = sqlite3.Row
    conn.execute("PRAGMA foreign_keys = ON")
    return conn


def get_db():
    if "db" not in g:
        g.db = connect(current_app)
    return g.db


def close_db(_exc=None):
    conn = g.pop("db", None)
    if conn is not None:
        conn.close()


def init_app(app):
    with closing(connect(app)) as conn:
        conn.executescript(SCHEMA)
    app.teardown_appcontext(close_db)
