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

CREATE FUNCTION snapshots_file_import(ids uuid[]) RETURNS TABLE (id uuid, snap jsonb)
    LANGUAGE sql STABLE AS 'SELECT t.id, to_jsonb(t) FROM file_import t WHERE t.id = ANY(ids)';

SELECT attach_log('file_import', 'file_import', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'file_import';
DROP TABLE file_import;
DROP FUNCTION snapshots_file_import(uuid[]);
DROP FUNCTION log_capture_file_import();
DROP TYPE study_form;
DROP TYPE import_mode;
