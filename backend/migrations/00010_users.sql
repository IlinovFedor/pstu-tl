-- Пользователи. Должность, ставка и диспетчерство привязаны к году (00011_year_teacher), здесь только учётка.
-- password_hash в снимок лога не входит: смена пароля пишет LogSet вида password_change без видимых изменений.
-- Системный пользователь (actor операций без человека) вставляется до подключения лога и лога создания
-- не имеет; поэтому UserService его не меняет

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'user';

-- роль не меняется после создания: admin заводится при развёртывании, system - этой миграцией, через API
-- создаются только user
CREATE TYPE user_role AS ENUM ('system', 'admin', 'user');

-- name уникально среди всех пользователей, включая удалённых: по нему импорт шахматки находит преподавателя
CREATE TABLE users (
    id            uuid PRIMARY KEY,
    login         text COLLATE ci NOT NULL UNIQUE CHECK (login <> ''),
    name          text COLLATE ci NOT NULL UNIQUE CHECK (name <> ''),
    role          user_role       NOT NULL,
    password_hash text,
    deleted_at    timestamptz
);

INSERT INTO users (id, login, name, role)
VALUES ('00000000-0000-7000-8000-000000000001', 'system', 'Система', 'system');

ALTER TABLE log_set ADD FOREIGN KEY (actor_id) REFERENCES users (id);

GRANT SELECT, INSERT ON users TO service;
GRANT UPDATE (login, name, password_hash, deleted_at) ON users TO service;

CREATE FUNCTION snapshot_user(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) - ''password_hash'' FROM users t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON users REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('user');
CREATE TRIGGER log_touch_update AFTER UPDATE ON users REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('user');
CREATE TRIGGER log_touch_delete AFTER DELETE ON users REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('user');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'user';
ALTER TABLE log_set DROP CONSTRAINT log_set_actor_id_fkey;
DROP TABLE users;
DROP FUNCTION snapshot_user(uuid);
DROP TYPE user_role;
