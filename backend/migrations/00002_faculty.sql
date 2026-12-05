-- Справочник: факультет. Имя уникально без учёта регистра среди всех строк, включая удалённые (ADR 0002)

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'faculty';

CREATE TABLE faculty (
    id         uuid PRIMARY KEY,
    name       text COLLATE ci NOT NULL UNIQUE CHECK (name <> ''),
    deleted_at timestamptz
);

GRANT SELECT, INSERT ON faculty TO service;
GRANT UPDATE (name, deleted_at) ON faculty TO service;

CREATE FUNCTION snapshot_faculty(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM faculty t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON faculty REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('faculty');
CREATE TRIGGER log_touch_update AFTER UPDATE ON faculty REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('faculty');
CREATE TRIGGER log_touch_delete AFTER DELETE ON faculty REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('faculty');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'faculty';
DROP TABLE faculty;
DROP FUNCTION snapshot_faculty(uuid);
