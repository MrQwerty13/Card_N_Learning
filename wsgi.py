import os

from cards_app import create_app

if __name__ == "__main__":
    # Локальный запуск «python wsgi.py»: временные входы (dev и по паролю)
    # включаем здесь же, ДО create_app. Gunicorn/Docker импортируют wsgi:app —
    # блок не выполняется, в проде DEV_LOGIN остаётся выключенным.
    os.environ.setdefault("DEV_LOGIN", "1")

app = create_app()

if __name__ == "__main__":
    app.run(debug=True, port=8080)
