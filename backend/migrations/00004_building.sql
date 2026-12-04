-- Справочник: корпус. Имя уникально без учёта регистра среди всех строк, включая удалённые (ADR 0002)

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'building';

CREATE TABLE building (
    id         uuid PRIMARY KEY,
    name       text COLLATE ci NOT NULL UNIQUE CHECK (name <> ''),
    deleted_at timestamptz
);

GRANT SELECT, INSERT ON building TO service;
GRANT UPDATE (name, deleted_at) ON building TO service;

CREATE FUNCTION snapshot_building(entity_id uuid) RETURNS jsonb
    LANGUAGE sql AS 'SELECT to_jsonb(t) FROM building t WHERE t.id = entity_id';

SELECT attach_log('building', 'building', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'building';
DROP TABLE building;
DROP FUNCTION snapshot_building(uuid);
