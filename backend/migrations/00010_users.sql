-- Пользователи, включая преподавателей (ADR 0003). password_hash в снимок лога не входит: смена пароля
-- пишет LogSet вида password_change без видимых изменений. Системный пользователь (actor операций без
-- человека) вставляется до подключения лога и лога создания не имеет; поэтому UserService его не меняет

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'user';

CREATE TYPE user_role AS ENUM (
    'admin', 'dispatcher', 'assistant', 'associate_professor', 'department_head', 'professor',
    'senior_lecturer', 'dean', 'system'
);

CREATE TYPE teacher_wage AS ENUM ('quarter', 'half', 'full');

CREATE TABLE users (
    id            uuid PRIMARY KEY,
    login         text COLLATE ci NOT NULL UNIQUE CHECK (login <> ''),
    name          text COLLATE ci NOT NULL CHECK (name <> ''),
    role          user_role       NOT NULL,
    department_id uuid REFERENCES department (id),
    wage          teacher_wage,
    password_hash text,
    deleted_at    timestamptz,
    UNIQUE (department_id, name),
    -- кафедры нет только у служебных ролей, ставка есть только у должностей
    CHECK ((role IN ('admin', 'system')) = (department_id IS NULL)),
    CHECK ((role IN ('admin', 'system', 'dispatcher')) = (wage IS NULL))
);

INSERT INTO users (id, login, name, role)
VALUES ('00000000-0000-7000-8000-000000000001', 'system', 'Система', 'system');

ALTER TABLE log_set ADD FOREIGN KEY (actor_id) REFERENCES users (id);

GRANT SELECT, INSERT ON users TO service;
GRANT UPDATE (login, name, role, department_id, wage, password_hash, deleted_at) ON users TO service;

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
DROP TYPE teacher_wage;
DROP TYPE user_role;
