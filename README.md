# 🃏 Карточки — базовый проект (Flask)

Что уже работает: dev-вход, папки и карточки, режимы «Изучение» и «Тест» (Free), общий финальный экран
со статистикой, рейтинг (4 вкладки, сортировка по общему/среднему времени), серверный статус подписки
(Free / триал 72 ч / PRO), защита триала по устройству, PRO-эндпоинт массового импорта, светлая/тёмная тема.

Заготовки (кнопки есть, логики нет): Спринт, Диктант, Собери фразу, страница оплаты, OAuth, платежи.

## Запуск
```bash
python -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
DEV_LOGIN=1 flask --app wsgi run --debug        # http://localhost:5000
python -m unittest discover -s tests -t . -v    # тесты
```
Docker: `docker compose up --build` → http://localhost:8080

## Как пощупать PRO
Первый вход на устройстве даёт триал на 3 дня. Чтобы сбросить: удалить `cards.db` и очистить localStorage.
Выдать PRO вручную: `flask --app wsgi grant-pro ИМЯ 30` (30 дней).

## Дальше
Идти по `tasks/01…08` по порядку. Для агентов: `AGENTS.md`.
