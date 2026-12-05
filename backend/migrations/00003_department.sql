-- Справочник: кафедра. Имя уникально без учёта регистра среди всех строк, включая удалённые (ADR 0002)

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'department';

CREATE TABLE department (
    id         uuid PRIMARY KEY,
    name       text COLLATE ci NOT NULL UNIQUE CHECK (name <> ''),
    deleted_at timestamptz
);

GRANT SELECT, INSERT ON department TO service;
GRANT UPDATE (name, deleted_at) ON department TO service;

CREATE FUNCTION snapshot_department(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM department t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON department REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('department');
CREATE TRIGGER log_touch_update AFTER UPDATE ON department REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('department');
CREATE TRIGGER log_touch_delete AFTER DELETE ON department REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('department');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'department';
DROP TABLE department;
DROP FUNCTION snapshot_department(uuid);
