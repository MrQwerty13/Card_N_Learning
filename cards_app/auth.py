from functools import wraps

from flask import jsonify, session

from .db import get_db
from .subscription import TRIAL_MS, now_ms, user_status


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
