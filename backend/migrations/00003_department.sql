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

CREATE FUNCTION snapshot_department(entity_id uuid) RETURNS jsonb
    LANGUAGE sql AS 'SELECT to_jsonb(t) FROM department t WHERE t.id = entity_id';

SELECT attach_log('department', 'department', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'department';
DROP TABLE department;
DROP FUNCTION snapshot_department(uuid);
