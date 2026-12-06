# 05. Вход через Яндекс / VK ID и защита триала (Блок 4.2 ТЗ) — сервер
Сейчас: `POST /api/auth/dev` (только при `DEV_LOGIN=1`). Триал уже выдаётся на сервере: один раз при создании аккаунта, один раз на `deviceId` (`trial_devices`).
Сделать:
- OAuth Яндекс и VK ID: `/api/auth/yandex/start|callback`, `/api/auth/vk/start|callback` (state против CSRF), `provider`/`provider_uid` пишем в `users`, дальше — `find_or_create_user` и запись `session["uid"]`.
- Cookie сессии с `Secure` за HTTPS (`COOKIE_SECURE=1`) и настоящий `SECRET_KEY`.
- `deviceId` на клиенте продублировать в localStorage + IndexedDB + cookie (10 лет) — как в ТЗ. Это лишь доп. сигнал: клиентские хранилища очищаются, поэтому решение о триале остаётся на сервере.
- По желанию: лимит триалов на IP за период.
- Тест: уже есть `test_trial_once_per_device`; добавить сценарии OAuth на моках.
