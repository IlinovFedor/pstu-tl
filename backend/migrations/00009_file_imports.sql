-- Загруженные файлы РНК, models.FileImport. Сам файл лежит в FileStorage, в БД только его данные

-- +goose Up

CREATE TABLE file_imports (
    id         uuid         PRIMARY KEY,
    year_id    uuid         NOT NULL REFERENCES years (id) ON DELETE RESTRICT,
    name       text         NOT NULL, -- имя загруженного файла, не уникально
    hash       text         NOT NULL, -- хеш разобранных строк
    mode       import_mode  NOT NULL,
    -- галочки «обнулить строки, которых нет в файле»; приложение сортирует и убирает повторы
    zero_forms study_form[] NOT NULL DEFAULT '{}' CHECK (array_position(zero_forms, NULL) IS NULL),
    deleted_at timestamptz  NULL,
    -- галочки только при «Перезаписать»
    CONSTRAINT file_imports_zero_forms_mode_check CHECK (mode = 'replace' OR cardinality(zero_forms) = 0)
);

-- Один и тот же файл не загружается в год дважды: GetFileImportByHash ищет по этому индексу.
-- Восстановление удалённого файла при живом дубле тоже упирается в него
CREATE UNIQUE INDEX file_imports_year_id_hash_key ON file_imports (year_id, hash) WHERE deleted_at IS NULL;
-- список файлов года, с удалёнными
CREATE INDEX file_imports_year_id_idx ON file_imports (year_id);

-- +goose StatementBegin
-- file_import_state состояние файла в форме FileImportData; NULL, если файла нет
CREATE FUNCTION file_import_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object(
    'name', f.name,
    'hash', f.hash,
    'options', jsonb_build_object('mode', f.mode, 'zero_forms', to_jsonb(f.zero_forms)),
    'deleted_at', f.deleted_at
)
FROM file_imports f
WHERE f.id = file_import_state.id
$$;
-- +goose StatementEnd

CREATE TABLE file_import_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES file_imports (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - файл загружен в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX file_import_logs_entity_id_log_set_id_idx ON file_import_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON file_imports
    FOR EACH ROW EXECUTE FUNCTION log_before('file_import_logs', 'file_import_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON file_imports
    FOR EACH ROW EXECUTE FUNCTION log_after('file_import_logs', 'file_import_state', 'id');

-- +goose Down

DROP TABLE file_import_logs;
DROP TABLE file_imports;
DROP FUNCTION file_import_state(uuid);
