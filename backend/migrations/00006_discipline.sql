-- Справочник: дисциплина. Имя уникально без учёта регистра среди всех строк, включая удалённые (ADR 0002)

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'discipline';

CREATE TABLE discipline (
    id         uuid PRIMARY KEY,
    name       text COLLATE ci NOT NULL UNIQUE CHECK (name <> ''),
    deleted_at timestamptz
);

GRANT SELECT, INSERT ON discipline TO service;
GRANT UPDATE (name, deleted_at) ON discipline TO service;

CREATE FUNCTION snapshot_discipline(entity_id uuid) RETURNS jsonb
    LANGUAGE sql AS 'SELECT to_jsonb(t) FROM discipline t WHERE t.id = entity_id';

SELECT attach_log('discipline', 'discipline', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'discipline';
DROP TABLE discipline;
DROP FUNCTION snapshot_discipline(uuid);
