-- Справочник: специальность. Имя уникально без учёта регистра среди всех строк, включая удалённые (ADR 0002)

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'specialization';

CREATE TABLE specialization (
    id         uuid PRIMARY KEY,
    name       text COLLATE ci NOT NULL UNIQUE CHECK (name <> ''),
    deleted_at timestamptz
);

GRANT SELECT, INSERT ON specialization TO service;
GRANT UPDATE (name, deleted_at) ON specialization TO service;

CREATE FUNCTION snapshots_specialization(ids uuid[]) RETURNS TABLE (id uuid, snap jsonb)
    LANGUAGE sql STABLE AS 'SELECT t.id, to_jsonb(t) FROM specialization t WHERE t.id = ANY(ids)';

SELECT attach_log('specialization', 'specialization', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'specialization';
DROP TABLE specialization;
DROP FUNCTION snapshots_specialization(uuid[]);
DROP FUNCTION log_capture_specialization();
