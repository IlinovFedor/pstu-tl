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

CREATE FUNCTION snapshot_faculty(entity_id uuid) RETURNS jsonb
    LANGUAGE sql AS 'SELECT to_jsonb(t) FROM faculty t WHERE t.id = entity_id';

SELECT attach_log('faculty', 'faculty', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'faculty';
DROP TABLE faculty;
DROP FUNCTION snapshot_faculty(uuid);
