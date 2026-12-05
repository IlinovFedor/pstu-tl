-- Справочник: аудитория корпуса. Имя уникально в корпусе без учёта регистра, включая удалённые (ADR 0002)

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'classroom';

CREATE TABLE classroom (
    id          uuid PRIMARY KEY,
    building_id uuid            NOT NULL REFERENCES building (id),
    name        text COLLATE ci NOT NULL CHECK (name <> ''),
    deleted_at  timestamptz,
    UNIQUE (building_id, name)
);

GRANT SELECT, INSERT ON classroom TO service;
GRANT UPDATE (building_id, name, deleted_at) ON classroom TO service;

CREATE FUNCTION snapshot_classroom(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM classroom t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON classroom REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('classroom');
CREATE TRIGGER log_touch_update AFTER UPDATE ON classroom REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('classroom');
CREATE TRIGGER log_touch_delete AFTER DELETE ON classroom REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('classroom');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'classroom';
DROP TABLE classroom;
DROP FUNCTION snapshot_classroom(uuid);
