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

CREATE FUNCTION snapshots_classroom(ids uuid[]) RETURNS TABLE (id uuid, snap jsonb)
    LANGUAGE sql STABLE AS 'SELECT t.id, to_jsonb(t) FROM classroom t WHERE t.id = ANY(ids)';

SELECT attach_log('classroom', 'classroom', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'classroom';
DROP TABLE classroom;
DROP FUNCTION snapshots_classroom(uuid[]);
DROP FUNCTION log_capture_classroom();
