from flask import Blueprint, current_app, jsonify, request, session

from .auth import current_user, find_or_create_user, login_required, pro_required, verify_password
from .db import get_db
from .subscription import PRO_MODES, VALID_MODES, now_ms, user_status

bp = Blueprint("api", __name__, url_prefix="/api")


def err(msg, status=400, **extra):
    return jsonify(error=msg, **extra), status


def body():
    return request.get_json(silent=True) or {}


def owns_folder(user, folder_id):
    return get_db().execute(
        "SELECT 1 FROM folders WHERE id = ? AND user_id = ?", (folder_id, user["id"])).fetchone() is not None


# ---------- auth ----------

@bp.post("/auth/dev")
def dev_login():
    """Заглушка вместо Яндекс/VK ID (см. tasks/05-oauth-and-trial.md)."""
    if not current_app.config["DEV_LOGIN"]:
        return err("dev-вход отключён", 404)
    data = body()
    name = str(data.get("name", "")).strip()
    if not 1 <= len(name) <= 40:
        return err("имя: от 1 до 40 символов")
    user = find_or_create_user(get_db(), "dev", name.lower(), name, str(data.get("deviceId", ""))[:100])
    session.clear()
    session["uid"] = user["id"]
    session.permanent = True
    return jsonify(status="ok")


@bp.post("/auth/logout")
def logout():
    session.clear()
    return "", 204


@bp.post("/auth/login")
def password_login():
    """ВРЕМЕННЫЙ вход по логину+паролю до OAuth (tasks/05). Как и dev-вход — только при DEV_LOGIN."""
    if not current_app.config["DEV_LOGIN"]:
        return err("вход по паролю отключён", 404)
    data = body()
    login = str(data.get("login", "")).strip().lower()
    password = str(data.get("password", ""))
    if not (1 <= len(login) <= 80) or not password:
        return err("логин и пароль обязательны")
    row = get_db().execute(
        "SELECT password_hash FROM password_logins WHERE login = ?", (login,)).fetchone()
    if row is None or not verify_password(password, row["password_hash"]):
        return err("неверный логин или пароль", 401)
    # Тот же путь, что у dev-входа: аккаунт создаётся при первом входе,
    # триал выдаётся один раз на «устройство» pwd:<логин>.
    user = find_or_create_user(get_db(), "password", login, login, device_id=f"pwd:{login}")
    session.clear()
    session["uid"] = user["id"]
    session.permanent = True
    return jsonify(status="ok")


@bp.get("/me")
@login_required
def me(user):
    return jsonify(id=user["id"], name=user["name"], status=user_status(user),
                   paidUntil=user["paid_until"], bannerViews=user["banner_views"])


# ---------- folders ----------

@bp.get("/folders")
@login_required
def folders(user):
    rows = get_db().execute("""
        SELECT f.id, f.name, f.lang_front, f.lang_back,
               (SELECT COUNT(*) FROM cards c WHERE c.folder_id = f.id) AS cnt
        FROM folders f WHERE f.user_id = ? ORDER BY f.id DESC""", (user["id"],)).fetchall()
    return jsonify([{"id": r["id"], "name": r["name"], "langFront": r["lang_front"],
                     "langBack": r["lang_back"], "count": r["cnt"]} for r in rows])


@bp.post("/folders")
@login_required
def create_folder(user):
    data = body()
    name = str(data.get("name", "")).strip()
    if not 1 <= len(name) <= 80:
        return err("название папки: от 1 до 80 символов")
    lf, lb = str(data.get("langFront", ""))[:20], str(data.get("langBack", ""))[:20]
    db = get_db()
    cur = db.execute("INSERT INTO folders(user_id, name, lang_front, lang_back) VALUES(?,?,?,?)",
                     (user["id"], name, lf, lb))
    db.commit()
    return jsonify(id=cur.lastrowid, name=name, langFront=lf, langBack=lb, count=0), 201


@bp.delete("/folders/<int:fid>")
@login_required
def delete_folder(user, fid):
    db = get_db()
    db.execute("DELETE FROM folders WHERE id = ? AND user_id = ?", (fid, user["id"]))
    db.commit()
    return "", 204


# ---------- cards ----------

@bp.get("/folders/<int:fid>/cards")
@login_required
def cards(user, fid):
    if not owns_folder(user, fid):
        return err("папка не найдена", 404)
    rows = get_db().execute(
        "SELECT id, front, back, learned FROM cards WHERE folder_id = ? ORDER BY id", (fid,)).fetchall()
    return jsonify([{"id": r["id"], "front": r["front"], "back": r["back"],
                     "learned": bool(r["learned"])} for r in rows])


@bp.post("/folders/<int:fid>/cards")
@login_required
def create_card(user, fid):
    if not owns_folder(user, fid):
        return err("папка не найдена", 404)
    data = body()
    front, back = str(data.get("front", "")).strip(), str(data.get("back", "")).strip()
    if not (1 <= len(front) <= 300 and 1 <= len(back) <= 300):
        return err("обе стороны карточки: от 1 до 300 символов")
    db = get_db()
    cur = db.execute("INSERT INTO cards(folder_id, front, back) VALUES(?,?,?)", (fid, front, back))
    db.commit()
    return jsonify(id=cur.lastrowid, front=front, back=back, learned=False), 201


@bp.post("/folders/<int:fid>/import")
@pro_required  # PRO: массовый импорт; формат строки «слово;перевод»
def import_cards(user, fid):
    if not owns_folder(user, fid):
        return err("папка не найдена", 404)
    pairs = []
    for line in str(body().get("text", "")).split("\n"):
        front, sep, back = line.partition(";")
        front, back = front.strip(), back.strip()
        if sep and front and back and len(front) <= 300 and len(back) <= 300:
            pairs.append((fid, front, back))
        if len(pairs) >= 500:
            break
    db = get_db()
    db.executemany("INSERT INTO cards(folder_id, front, back) VALUES(?,?,?)", pairs)
    db.commit()
    return jsonify(imported=len(pairs))


@bp.delete("/cards/<int:cid>")
@login_required
def delete_card(user, cid):
    db = get_db()
    db.execute("DELETE FROM cards WHERE id = ? AND folder_id IN (SELECT id FROM folders WHERE user_id = ?)",
               (cid, user["id"]))
    db.commit()
    return "", 204


@bp.post("/cards/<int:cid>/learned")
@login_required
def set_learned(user, cid):
    db = get_db()
    db.execute("UPDATE cards SET learned = ? WHERE id = ? "
               "AND folder_id IN (SELECT id FROM folders WHERE user_id = ?)",
               (1 if body().get("learned") else 0, cid, user["id"]))
    db.commit()
    return "", 204


# ---------- results & leaderboard ----------

@bp.post("/results")
@login_required
def add_result(user):
    d = body()
    try:
        folder_id, total_ms = int(d["folderId"]), int(d["totalMs"])
        ok, questions, mode = int(d["ok"]), int(d["questions"]), str(d["mode"])
    except (KeyError, TypeError, ValueError):
        return err("неверный запрос")
    if mode not in VALID_MODES:
        return err("неверный режим")
    if mode in PRO_MODES and user_status(user) == "basic":
        return err("Нужна подписка PRO", 402, code="pro_required")
    # Минимальная защита от накрутки: быстрее 300 мс на вопрос — нереально.
    if questions <= 0 or not 0 <= ok <= questions or total_ms < questions * 300:
        return err("некорректный результат")
    if not owns_folder(user, folder_id):
        return err("папка не найдена", 404)

    ranked = ok * 100 >= questions * 80  # в рейтинг попадает точность >= 80%
    if ranked:
        db = get_db()
        db.execute(
            "INSERT INTO results(user_id, folder_id, mode, total_ms, avg_ms, ok, questions, created_at)"
            " VALUES(?,?,?,?,?,?,?,?)",
            (user["id"], folder_id, mode, total_ms, total_ms // questions, ok, questions, now_ms()))
        db.commit()
    return jsonify(ranked=ranked)


@bp.get("/leaderboard")
@login_required
def leaderboard(user):
    """Лучший результат каждого пользователя по режиму. Открыт всем, включая Free."""
    mode = request.args.get("mode", "test")
    if mode not in VALID_MODES:
        mode = "test"
    col = "avg_ms" if request.args.get("sort") == "avg" else "total_ms"  # из белого списка
    rows = get_db().execute(f"""
        SELECT u.name, MIN(r.{col}) AS best, r.total_ms, r.avg_ms, r.ok, r.questions
        FROM results r JOIN users u ON u.id = r.user_id
        WHERE r.mode = ? AND r.questions >= 5
        GROUP BY r.user_id ORDER BY best ASC LIMIT 20""", (mode,)).fetchall()
    return jsonify([{"name": r["name"], "totalMs": r["total_ms"], "avgMs": r["avg_ms"],
                     "ok": r["ok"], "questions": r["questions"]} for r in rows])
