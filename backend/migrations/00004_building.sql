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

CREATE FUNCTION snapshot_building(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM building t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON building REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('building');
CREATE TRIGGER log_touch_update AFTER UPDATE ON building REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('building');
CREATE TRIGGER log_touch_delete AFTER DELETE ON building REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('building');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'building';
DROP TABLE building;
DROP FUNCTION snapshot_building(uuid);
