-- Импортированный файл. Байты хранит storage на диске под именем id. Один файл в году загружается
-- один раз: хеш уникален и среди удалённых, удалённый дубль восстанавливают, а не импортируют заново

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'file_import';

CREATE TYPE import_mode AS ENUM ('replace', 'increment');

CREATE TYPE study_form AS ENUM ('full_time', 'part_time', 'postgraduate');

CREATE TABLE file_import (
    id         uuid PRIMARY KEY,
    year_id    uuid         NOT NULL REFERENCES year (id),
    name       text         NOT NULL,
    hash       text         NOT NULL,
    mode       import_mode  NOT NULL,
    zero_forms study_form[] NOT NULL DEFAULT '{}',
    deleted_at timestamptz,
    UNIQUE (year_id, hash)
);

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
DROP TYPE study_form;
DROP TYPE import_mode;
