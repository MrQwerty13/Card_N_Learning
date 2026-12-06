from functools import wraps

import hashlib
import hmac
import secrets

from flask import jsonify, session

from .db import get_db
from .subscription import TRIAL_MS, now_ms, user_status

# ---------- временный вход по паролю (до OAuth, tasks/05) ----------

_PBKDF2_ITERATIONS = 100_000

# Кого подсадить в БД при каждом старте приложения (идемпотентно).
SEED_PASSWORD_LOGINS = [("misha", "admin")]


def hash_password(password: str) -> str:
    salt = secrets.token_hex(16)
    dk = hashlib.pbkdf2_hmac("sha256", password.encode(), bytes.fromhex(salt), _PBKDF2_ITERATIONS)
    return f"pbkdf2${salt}${dk.hex()}"


def verify_password(password: str, stored: str) -> bool:
    try:
        algo, salt, want = stored.split("$")
        if algo != "pbkdf2":
            return False
        dk = hashlib.pbkdf2_hmac("sha256", password.encode(), bytes.fromhex(salt), _PBKDF2_ITERATIONS)
        return hmac.compare_digest(dk.hex(), want)
    except (ValueError, TypeError):
        return False


def seed_password_logins(conn):
    """Добавляет временные логины в БД (пароль в БД — только хешем)."""
    for login, password in SEED_PASSWORD_LOGINS:
        if conn.execute("SELECT 1 FROM password_logins WHERE login = ?", (login,)).fetchone():
            continue
        conn.execute("INSERT INTO password_logins(login, password_hash) VALUES(?, ?)",
                     (login, hash_password(password)))
    conn.commit()


def current_user():
    uid = session.get("uid")
    if uid is None:
        return None
    return get_db().execute("SELECT * FROM users WHERE id = ?", (uid,)).fetchone()


def login_required(f):
    @wraps(f)
    def wrapper(*args, **kwargs):
        user = current_user()
        if user is None:
            return jsonify(error="нужно войти"), 401
        return f(user, *args, **kwargs)
    return wrapper


def pro_required(f):
    """Пропускает только PRO или триал. Проверка на сервере, а не только скрытая кнопка."""
    @login_required
    @wraps(f)
    def wrapper(user, *args, **kwargs):
        if user_status(user) == "basic":
            return jsonify(error="Нужна подписка PRO", code="pro_required"), 402
        return f(user, *args, **kwargs)
    return wrapper


def find_or_create_user(db, provider, uid, name, device_id):
    """Находит пользователя или создаёт нового.

    Триал выдаётся ТОЛЬКО при создании аккаунта и только если device_id ещё не
    получал триал (защита от мультиаккаунтов; решение принимает сервер).
    """
    db.execute("BEGIN IMMEDIATE")
    try:
        row = db.execute(
            "SELECT * FROM users WHERE provider = ? AND provider_uid = ?", (provider, uid)).fetchone()
        if row:
            db.commit()
            return row

        now = now_ms()
        paid_until = trial_used_at = 0
        if device_id and not db.execute(
                "SELECT 1 FROM trial_devices WHERE device_id = ?", (device_id,)).fetchone():
            trial_used_at, paid_until = now, now + TRIAL_MS
            db.execute("INSERT INTO trial_devices(device_id, claimed_at) VALUES(?, ?)", (device_id, now))

        cur = db.execute(
            "INSERT INTO users(provider, provider_uid, name, paid_until, trial_used_at, created_at)"
            " VALUES(?, ?, ?, ?, ?, ?)", (provider, uid, name, paid_until, trial_used_at, now))
        db.commit()
        return db.execute("SELECT * FROM users WHERE id = ?", (cur.lastrowid,)).fetchone()
    except Exception:
        db.rollback()
        raise
