import os
import time
from contextlib import closing

import click
from flask import Flask, send_from_directory

from . import db
from .auth import seed_password_logins
from .subscription import TRIAL_MS


def create_app(config=None):
    app = Flask(__name__, static_folder="static", static_url_path="")
    app.config.update(
        SECRET_KEY=os.environ.get("SECRET_KEY", "dev-only-change-me"),
        DB_PATH=os.environ.get("DB_PATH", "cards.db"),
        DEV_LOGIN=os.environ.get("DEV_LOGIN") == "1",  # dev-вход без OAuth; в проде выключить
        SESSION_COOKIE_SAMESITE="Lax",
        SESSION_COOKIE_SECURE=os.environ.get("COOKIE_SECURE") == "1",  # включить за HTTPS
        PERMANENT_SESSION_LIFETIME=30 * 24 * 3600,
        MAX_CONTENT_LENGTH=1024 * 1024,
    )
    if config:
        app.config.update(config)

    db.init_app(app)
    with closing(db.connect(app)) as conn:  # временные парольные логины (misha/admin)
        seed_password_logins(conn)

    from .api import bp
    app.register_blueprint(bp)

    @app.get("/")
    def index():
        return send_from_directory(app.static_folder, "index.html")

    @app.cli.command("grant-pro")
    @click.argument("name")
    @click.argument("days", type=int)
    def grant_pro(name, days):
        """Выдать PRO вручную: flask --app wsgi grant-pro NAME DAYS"""
        conn = db.connect(app)
        until = int(time.time() * 1000) + days * 86400000
        cur = conn.execute(
            "UPDATE users SET paid_until = ? WHERE lower(name) = lower(?)", (until, name))
        conn.commit()
        conn.close()
        click.echo(f"обновлено пользователей: {cur.rowcount}")

    return app
