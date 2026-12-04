-- Общая часть: коллация, лог и его триггеры. Роли migrator и service создаёт init-скрипт,
-- миграции катит migrator и владеет всеми объектами. См. docs/adr/0004

-- +goose Up
CREATE COLLATION ci (provider = icu, locale = 'und-u-ks-level2', deterministic = false);

GRANT USAGE ON SCHEMA public TO service;

-- бизнес-домены лога; значение добавляет миграция сущности
CREATE TYPE log_domain AS ENUM ();

CREATE TYPE log_set_kind AS ENUM (
    'create', 'update', 'delete', 'restore', 'batch_edit', 'import',
    'file_delete', 'file_restore', 'revert', 'autofill', 'autoremove', 'password_change'
);

-- FK year_id и actor_id добавляют миграции year и users
CREATE TABLE log_set (
    id                 uuid PRIMARY KEY,
    actor_id           uuid         NOT NULL,
    kind               log_set_kind NOT NULL,
    year_id            uuid,
    reverts_log_set_id uuid REFERENCES log_set (id)
);
CREATE INDEX ON log_set (year_id, id);

-- снимок целой бизнес-сущности до и после одного SQL-statement'а; new IS NULL только внутри statement'а
CREATE TABLE log (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    log_set_id uuid       NOT NULL REFERENCES log_set (id),
    domain     log_domain NOT NULL,
    entity_id  uuid       NOT NULL,
    prev       jsonb,
    new        jsonb
);
CREATE INDEX ON log (log_set_id, id);
CREATE INDEX ON log (entity_id, id);
CREATE UNIQUE INDEX log_open ON log (log_set_id, domain, entity_id) WHERE new IS NULL;

GRANT SELECT, INSERT ON log_set TO service;
GRANT SELECT ON log TO service;

-- +goose StatementBegin
-- log_snapshot текущий снимок сущности через snapshot_<domain>(id); NULL, если её нет
CREATE FUNCTION log_snapshot(d log_domain, entity_id uuid) RETURNS jsonb
    LANGUAGE plpgsql AS
$$
DECLARE
    res jsonb;
BEGIN
    EXECUTE format('SELECT snapshot_%s($1)', d) INTO res USING entity_id;
    RETURN res;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- log_capture BEFORE ROW: при первом касании сущности в statement'е открывает её лог с prev = снимок до
-- изменения. Row-level BEFORE видит только уже обработанные строки statement'а, поэтому на первой строке
-- сущности снимок ещё нетронутый. TG_ARGV: домен, колонка с id сущности
CREATE FUNCTION log_capture() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS
$$
DECLARE
    ls  uuid       := nullif(current_setting('app.log_set_id', true), '')::uuid;
    d   log_domain := TG_ARGV[0]::log_domain;
    ids uuid[];
    eid uuid;
BEGIN
    IF ls IS NULL THEN
        RAISE EXCEPTION 'write to % outside of LogSet: app.log_set_id is not set', TG_TABLE_NAME;
    END IF;
    IF TG_OP <> 'INSERT' THEN
        ids := ids || (to_jsonb(OLD) ->> TG_ARGV[1])::uuid;
    END IF;
    IF TG_OP <> 'DELETE' THEN
        ids := ids || (to_jsonb(NEW) ->> TG_ARGV[1])::uuid;
    END IF;
    FOREACH eid IN ARRAY ids LOOP
        IF NOT EXISTS (SELECT FROM log l
                       WHERE l.log_set_id = ls AND l.domain = d AND l.entity_id = eid AND l.new IS NULL) THEN
            INSERT INTO log (log_set_id, domain, entity_id, prev) VALUES (ls, d, eid, log_snapshot(d, eid));
        END IF;
    END LOOP;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- log_flush AFTER STATEMENT: закрывает открытые логи операции снимком после statement'а
CREATE FUNCTION log_flush() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS
$$
BEGIN
    UPDATE log l
    SET new = log_snapshot(l.domain, l.entity_id)
    WHERE l.log_set_id = nullif(current_setting('app.log_set_id', true), '')::uuid
      AND l.new IS NULL;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- attach_log вешает лог на таблицу домена d; id_col - колонка с id бизнес-сущности
-- (id у самой сущности, record_id у связок записи). d - текст: значение, добавленное ADD VALUE
-- в этой же транзакции, использовать нельзя, а приводится оно только при срабатывании триггера
CREATE FUNCTION attach_log(tbl regclass, d text, id_col text) RETURNS void
    LANGUAGE plpgsql AS
$$
BEGIN
    EXECUTE format('CREATE TRIGGER log_capture BEFORE INSERT OR UPDATE OR DELETE ON %s '
                       'FOR EACH ROW EXECUTE FUNCTION log_capture(%L, %L)', tbl, d, id_col);
    EXECUTE format('CREATE TRIGGER log_flush AFTER INSERT OR UPDATE OR DELETE ON %s '
                       'FOR EACH STATEMENT EXECUTE FUNCTION log_flush()', tbl);
END
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION attach_log(regclass, text, text) FROM PUBLIC;

-- +goose Down
DROP FUNCTION attach_log(regclass, text, text);
DROP FUNCTION log_flush();
DROP FUNCTION log_capture();
DROP FUNCTION log_snapshot(log_domain, uuid);
DROP TABLE log;
DROP TABLE log_set;
DROP TYPE log_set_kind;
DROP TYPE log_domain;
REVOKE USAGE ON SCHEMA public FROM service;
DROP COLLATION ci;
