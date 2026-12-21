# Cards_N_Learning

Личное веб-приложение для изучения иностранных слов по карточкам (en/fr/de → ru).

> **⚠️ Предупреждение:** приложение работает **без входа и авторизации**.
> Адрес и порт задаются в файле **`.env`** (по умолчанию — только
> `127.0.0.1:8080`). **Не открывайте его в сеть без авторизации** —
> при `HOST=0.0.0.0` (или IP машины) данные будут доступны любому,
> кто сможет достучаться до порта.

## Запуск

```bash
make run          # go run ./cmd/app (учитывает .env) → http://127.0.0.1:8080
make build        # бинарник в bin/cards
make test         # тесты
make check        # vet + тесты + тесты с -race
make backup       # копия БД с меткой времени в backups/
```

Адрес/порт/пояс/переводчик — в файле `.env` (см. «Конфигурация» ниже).

## Docker

```bash
make docker-up     # docker compose up --build -d (учитывает .env)
make docker-down   # остановить
# или вручную:
make docker-build
docker run --rm -p 127.0.0.1:8080:8080 \
  -v cards-data:/data cards-n-learning   # volume: cards-data
```

- **Адрес и порт — в `.env`** (`HOST` = IP, `PORT` = порт): docker compose
  читает его сам, `make run` тоже. Пример для сервера: `HOST=0.0.0.0`,
  `PORT=8080` → после `make docker-up` приложение слушает все интерфейсы.
  Значение `HOST` может быть и конкретным IP (`192.168.1.5`) — публикация
  пойдёт только на этот адрес.
- Данные (SQLite) живут в named volume проекта (`card_n_learning_cards-data`
  → `/data/app.db`); `docker compose down` volume не трогает.
  Бэкап на хост:
  `docker compose up -d && docker compose cp cards:/data/app.db ./backups/app.db`.
- Внутри контейнера приложение всегда слушает `0.0.0.0:8080` — какие именно
  адрес/порт видны снаружи, решает `HOST`/`PORT` из `.env`.
- Часовой пояс для локальных дат статистики: `TZ=Europe/Moscow` в `.env`.

## Конфигурация

Все настройки — в файле **`.env`** в корне проекта (шаблон: `.env.example`;
сам `.env` в git не попадает). `make run` и `docker compose` читают его
автоматически; у `docker compose` переменная из окружения shell имеет
приоритет над `.env`.

| Переменная | По умолчанию | Описание |
| --- | --- | --- |
| `HOST` | `127.0.0.1` | Адрес доступа: `127.0.0.1` (только эта машина), `0.0.0.0` (все интерфейсы) или конкретный IP. Для `make run` — адрес слушателя, для Docker — адрес публикации порта. |
| `PORT` | `8080` | Порт (снаружи; в контейнере внутри всегда 8080) |
| `DB_PATH` | `./data/app.db` | Путь к SQLite-базе (только `make run` вне Docker) |
| `TZ` | `UTC` | Часовой пояс для дат статистики (в контейнере) |
| `TRANSLATE_PROVIDER` | `mymemory` | Провайдер автоперевода: `mymemory`, `none`, `fake` |

## Провайдер перевода

Выбран **MyMemory** (`api.mymemory.translated.net`) — почему: документированный
бесплатный API без ключа (5000 символов в день на IP; для личного приложения
с кэшем переводов в SQLite достаточно). Альтернативы отклонены: недокументированный
Google `translate_a/single` отвечает 429 и может быть заблокирован в любой момент;
LibreTranslate и DeepL требуют ключ или платную подписку.

## HTTP API (примеры с curl)

Все данные — JSON, ошибки в формате `{"error": {"code", "message"}}`.

```bash
# создать стопку
curl -X POST localhost:8080/api/decks -d '{"title":"Путешествия","language":"en"}'
# → {"id":1,"title":"Путешествия","language":"en",...}

# список стопок (со счётчиками карточек и повторений на сегодня)
curl localhost:8080/api/decks

# добавить карточку
curl -X POST localhost:8080/api/decks/1/cards \
  -d '{"word":"ticket","translation":"билет"}'
# → {"id":1,"word":"ticket","status":"new","box":1,...}

# дубликат в одной стопке → 409 {"error":{"code":"duplicate",...}}

# карточки стопки + поиск по слову/переводу
curl "localhost:8080/api/decks/1/cards?q=tic"

# перевод (кэш проверяется первым)
curl "localhost:8080/api/translate?q=hello&from=en&to=ru"
# → {"text":"привет","provider":"mymemory","cached":false}
# повторно → {"text":"привет","provider":"cache","cached":true}
# при недоступном переводе → 503 {"error":{"code":"unavailable",...}}
# и пользователь вводит перевод вручную

# быстрый импорт: предпросмотр (форматы: "слово", "слово - перевод", "слово;перевод";
# строки без перевода автопереводятся, дубликаты помечаются, лимит 200 строк)
curl -X POST localhost:8080/api/decks/1/import/preview \
  -d '{"text":"apple - яблоко\nbanana\ncherry;вишня"}'
# → {"rows":[{"word":"apple",...,"selected":true,"duplicate":false}, ...]}

# сохранение подтверждённых строк одной транзакцией
curl -X POST localhost:8080/api/decks/1/import/commit \
  -d '{"rows":[{"word":"apple","translation":"яблоко"},{"word":"banana","translation":"банан"}]}'
# → {"imported":2}

# сессия обучения: scope=deck|all|due, limit=10|20|0(все), shuffle, mode=cards|choice|typing,
# direction=forward|reverse; mode=choice добавляет 4 варианта ответа к каждой карточке
curl "localhost:8080/api/study/queue?scope=deck&deck=1&mode=choice&shuffle=false"
# → {"cards":[{"id":1,"word":"cat",...,"options":["кот","собака",...]}],"total":4}
# scope=due по умолчанию без shuffle — самые просроченные первыми

# отправка ответов (одним или пачкой) — двигает Лейтнера и пишет историю
curl -X POST localhost:8080/api/study/answers \
  -d '{"answers":[{"card_id":1,"result":"correct","mode":"choice","direction":"forward","response_ms":1200}]}'
# → {"applied":[{"card_id":1,"box":2,"status":"learning","next_review_at":"..."}]}

# статистика: стопки, рейтинг, статусы/коробки карточек, точность, серия дней,
# дневная активность за 30 дней
curl localhost:8080/api/stats
# → {"decks":2,"cards":{"total":57,"new":30,...},"boxes":[10,12,9,8,18],
#    "due":12,"rating":167,"reviews":{"total":120,"correct":90,"accuracy":75,
#    "streak_days":3,"daily":[{"date":"2026-12-21","total":10,"correct":8},...]}}

# экспорт всех данных (стопки, карточки с расписанием, история ответов)
curl -OJ localhost:8080/api/export
# → файл cards_n_learning_ГГГГ-ММ-ДД.json

# импорт: mode=merge (по умолчанию) — добавить к имеющемуся,
# mode=replace — полностью заменить текущие данные
curl -X POST "localhost:8080/api/import?mode=merge" \
  --data-binary @cards_n_learning_2026-12-21.json
# → {"mode":"merge","decks_created":1,"decks_merged":0,
#    "cards_created":2,"cards_skipped":0,"reviews_imported":1}

# переименовать / удалить стопку
curl -X PATCH localhost:8080/api/decks/1 -d '{"title":"Поездки"}'
curl -X DELETE localhost:8080/api/decks/1

# изменить карточку (переместить: {"deck_id":2}) / удалить
curl -X PATCH localhost:8080/api/cards/1 -d '{"note":"на поезд"}'
curl -X DELETE localhost:8080/api/cards/1
```

## Интерфейс (этап 6)

После `make run` откройте **http://127.0.0.1:8080/** — ванильный HTML/CSS/JS
(без сборщиков, встроен в бинарь через `embed`), hash-роутинг:

- **Стопки** (`#/decks`) — создание/переименование/удаление, счётчики
  карточек и повторений;
- **Стопка** (`#/decks/1`) — таблица карточек с поиском, добавление
  (с кнопкой автоперевода), редактирование, перемещение между стопками,
  удаление, быстрый импорт с предпросмотром и выбором строк;
- **Повторение** (`#/study`) — настройка сессии (что повторять, режим
  «Карточки»/«Выбор ответа»/«Написание», направление, лимит, shuffle)
  и сама сессия: прогресс, оценка ответа, итоги;
- **Статистика** (`#/stats`) — рейтинг (баллы за освоенные слова),
  метрики (карточки, к повторению, выучено, точность, серия дней),
  статусы и коробки Лейтнера, график активности за 30 дней;
- **Данные** (внизу страницы стопок) — скачивание файла экспорта и
  импорт файла: «Добавить к имеющимся» (merge) или «Заменить всё»
  (replace, с подтверждением).

## Статус

Этапы 0–9 готовы: каркас, домен с интервалами Лейтнера, SQLite-схема,
стопки и карточки, перевод с кэшем, быстрый импорт, очередь повторения
с отправкой ответов, веб-интерфейс, статистика с рейтингом,
экспорт/импорт данных.
