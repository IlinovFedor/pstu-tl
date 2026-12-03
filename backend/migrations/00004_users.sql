-- Пользователи, models.User

-- +goose Up

CREATE TABLE users (
    id                    uuid        PRIMARY KEY,
    name                  text        NOT NULL UNIQUE CHECK (name <> '' AND name = lower(btrim(name))),
    role                  user_role   NOT NULL,
    associated_teacher_id uuid        NULL, -- FK на teachers в 00007
    password_hash         text        NOT NULL, -- не входит в UserData и в лог
    deleted_at            timestamptz NULL -- удалённый пользователь не может войти
);

-- +goose StatementBegin
-- user_state состояние пользователя в форме UserData, без password_hash; NULL, если пользователя нет
CREATE FUNCTION user_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object(
    'name', u.name,
    'role', u.role,
    'associated_teacher_id', u.associated_teacher_id,
    'deleted_at', u.deleted_at
)
FROM users u
WHERE u.id = user_state.id
$$;
-- +goose StatementEnd

CREATE TABLE user_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - пользователь создан в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX user_logs_entity_id_log_set_id_idx ON user_logs (entity_id, log_set_id);

-- Смена одного password_hash не требует LogSet и лога не пишет. DELETE без триггера: жёсткое удаление
-- пользователя с логами или LogSet всё равно не пройдёт по FK
CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OF name, role, associated_teacher_id, deleted_at ON users
    FOR EACH ROW EXECUTE FUNCTION log_before('user_logs', 'user_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OF name, role, associated_teacher_id, deleted_at ON users
    FOR EACH ROW EXECUTE FUNCTION log_after('user_logs', 'user_state', 'id');

-- Первый пользователь создаётся в LogSet, где он сам автор
ALTER TABLE log_sets
    ADD CONSTRAINT log_sets_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED;

-- +goose Down

ALTER TABLE log_sets DROP CONSTRAINT log_sets_actor_id_fkey;
DROP TABLE user_logs;
DROP TABLE users;
DROP FUNCTION user_state(uuid);
