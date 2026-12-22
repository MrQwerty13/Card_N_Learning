-- 003_password.sql — login/password replaces Yandex OAuth.
-- Existing rows keep their data; the first registration rebinds the
-- legacy passwordless user (id 1) exactly like the first OAuth login did.

ALTER TABLE users ADD COLUMN password_hash TEXT NOT NULL DEFAULT '';

-- Case-sensitive unique logins; partial so legacy empty logins never collide.
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_login ON users (login) WHERE login <> '';
