-- Импортированная шахматка. Байты хранит storage на диске под именем id. Живая шахматка в году одна:
-- новую загружают после удаления старой. hash - хеш плана строк без часов преподавателей

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'file_import';

CREATE TABLE file_import (
    id            uuid PRIMARY KEY,
    year_id       uuid NOT NULL REFERENCES year (id),
    name          text NOT NULL,
    hash          text NOT NULL,
    teacher_hours bool NOT NULL,
    deleted_at    timestamptz
);
CREATE INDEX ON file_import (year_id);
-- имя индекса ловит репозиторий: models.ErrLiveFileExists
CREATE UNIQUE INDEX file_import_live_year ON file_import (year_id) WHERE deleted_at IS NULL;

GRANT SELECT, INSERT ON file_import TO service;
GRANT UPDATE (deleted_at) ON file_import TO service;

CREATE FUNCTION snapshot_file_import(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM file_import t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON file_import REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('file_import');
CREATE TRIGGER log_touch_update AFTER UPDATE ON file_import REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('file_import');
CREATE TRIGGER log_touch_delete AFTER DELETE ON file_import REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('file_import');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'file_import';
DROP TABLE file_import;
DROP FUNCTION snapshot_file_import(uuid);
