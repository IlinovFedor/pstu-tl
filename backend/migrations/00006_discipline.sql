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

CREATE FUNCTION snapshot_discipline(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM discipline t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON discipline REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('discipline');
CREATE TRIGGER log_touch_update AFTER UPDATE ON discipline REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('discipline');
CREATE TRIGGER log_touch_delete AFTER DELETE ON discipline REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('discipline');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'discipline';
DROP TABLE discipline;
DROP FUNCTION snapshot_discipline(uuid);
