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

CREATE FUNCTION snapshots_department(ids uuid[]) RETURNS TABLE (id uuid, snap jsonb)
    LANGUAGE sql STABLE AS 'SELECT t.id, to_jsonb(t) FROM department t WHERE t.id = ANY(ids)';

SELECT attach_log('department', 'department', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'department';
DROP TABLE department;
DROP FUNCTION snapshots_department(uuid[]);
DROP FUNCTION log_capture_department();
