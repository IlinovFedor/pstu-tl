-- Состав года: пользователь в учебном году с должностью и ставкой этого года (или диспетчер года).
-- Назначить часы записи можно только человеку из состава года записи (record_teacher -> year_teacher).
-- Год и пользователь строки не меняются, у человека одна строка на год

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'year_teacher';

CREATE TYPE job AS ENUM (
    'dispatcher', 'assistant', 'associate_professor', 'department_head', 'professor', 'senior_lecturer', 'dean'
);

CREATE TABLE year_teacher (
    id         uuid PRIMARY KEY,
    year_id    uuid NOT NULL REFERENCES year (id),
    user_id    uuid NOT NULL REFERENCES users (id),
    job        job  NOT NULL,
    -- доля ставки; у диспетчера ставки нет
    wage       real CHECK (wage >= 0),
    deleted_at timestamptz,
    UNIQUE (year_id, user_id),
    CHECK ((job = 'dispatcher') = (wage IS NULL))
);
CREATE INDEX ON year_teacher (user_id);

GRANT SELECT, INSERT ON year_teacher TO service;
GRANT UPDATE (job, wage, deleted_at) ON year_teacher TO service;

CREATE FUNCTION snapshot_year_teacher(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM year_teacher t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON year_teacher REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('year_teacher');
CREATE TRIGGER log_touch_update AFTER UPDATE ON year_teacher REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('year_teacher');
CREATE TRIGGER log_touch_delete AFTER DELETE ON year_teacher REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('year_teacher');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'year_teacher';
DROP TABLE year_teacher;
DROP FUNCTION snapshot_year_teacher(uuid);
DROP TYPE job;
