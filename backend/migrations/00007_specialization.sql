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

CREATE FUNCTION snapshot_specialization(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM specialization t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON specialization REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('specialization');
CREATE TRIGGER log_touch_update AFTER UPDATE ON specialization REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('specialization');
CREATE TRIGGER log_touch_delete AFTER DELETE ON specialization REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('specialization');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'specialization';
DROP TABLE specialization;
DROP FUNCTION snapshot_specialization(uuid);
