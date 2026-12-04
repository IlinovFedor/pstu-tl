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
-- log_flush AFTER STATEMENT: закрывает открытые логи домена TG_ARGV[0] снимками после statement'а, одним
-- запросом через snapshots_<домен>(ids). В запросе с несколькими data-modifying CTE все AFTER-триггеры
-- срабатывают в конце запроса, первый закрывает все логи, остальные ничего не находят
CREATE FUNCTION log_flush() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS
$$
BEGIN
    EXECUTE format($q$
        UPDATE log l SET new = s.snap
        FROM %I(ARRAY(SELECT o.entity_id FROM log o
                      WHERE o.log_set_id = $1 AND o.domain = $2 AND o.new IS NULL)) s
        WHERE l.log_set_id = $1 AND l.domain = $2 AND l.new IS NULL AND l.entity_id = s.id$q$,
                   'snapshots_' || TG_ARGV[0])
        USING nullif(current_setting('app.log_set_id', true), '')::uuid, TG_ARGV[0]::log_domain;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- attach_log вешает лог на таблицу домена d: создаёт ей функцию log_capture_<таблица> и триггеры.
-- id_col - колонка с id бизнес-сущности (id у самой сущности, record_id у связок записи). Снимки домена
-- даёт snapshots_<d>(ids uuid[]) -> (id, snap): to_jsonb строки (у записи со связками), его создаёт миграция
-- сущности до attach_log.
--
-- log_capture_<таблица> BEFORE ROW: при первом касании сущности в statement'е открывает её лог с prev =
-- снимок до изменения. Row-level BEFORE видит только уже обработанные строки statement'а, поэтому на первой
-- строке сущности снимок ещё нетронутый. Вставка в таблицу самой сущности (id_col = id) создаёт её, prev = NULL
-- без снимка. Функция своя у каждой таблицы, чтобы не читать id через to_jsonb(NEW) и не звать снимок через
-- EXECUTE на каждую строку. Колонку с id сервис менять не может (поколоночные права), поэтому строка всегда
-- относится к одной сущности. d - текст: значение, добавленное ADD VALUE в этой же транзакции, использовать
-- нельзя, а в теле функции оно приводится только при срабатывании
CREATE FUNCTION attach_log(tbl regclass, d text, id_col text) RETURNS void
    LANGUAGE plpgsql AS
$$
DECLARE
    fn text := 'log_capture_' || (SELECT relname FROM pg_class WHERE oid = tbl);
BEGIN
    EXECUTE format($f$
CREATE FUNCTION %1$I() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS
$b$
#variable_conflict use_column
DECLARE
    ls  uuid := nullif(current_setting('app.log_set_id', true), '')::uuid;
    eid uuid;
BEGIN
    IF ls IS NULL THEN
        RAISE EXCEPTION 'write to %% outside of LogSet: app.log_set_id is not set', TG_TABLE_NAME;
    END IF;
    IF TG_OP = 'DELETE' THEN
        eid := OLD.%2$I;
    ELSE
        eid := NEW.%2$I;
    END IF;
    IF TG_OP = 'INSERT' AND %3$L THEN
        INSERT INTO log (log_set_id, domain, entity_id) VALUES (ls, %4$L, eid)
        ON CONFLICT (log_set_id, domain, entity_id) WHERE new IS NULL DO NOTHING;
    ELSIF NOT EXISTS (SELECT FROM log l
                      WHERE l.log_set_id = ls AND l.domain = %4$L AND l.entity_id = eid AND l.new IS NULL) THEN
        INSERT INTO log (log_set_id, domain, entity_id, prev)
        VALUES (ls, %4$L, eid, (SELECT s.snap FROM %5$I(ARRAY[eid]) s));
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$b$
$f$, fn, id_col, id_col = 'id', d, 'snapshots_' || d);
    EXECUTE format('CREATE TRIGGER log_capture BEFORE INSERT OR UPDATE OR DELETE ON %s '
                       'FOR EACH ROW EXECUTE FUNCTION %I()', tbl, fn);
    EXECUTE format('CREATE TRIGGER log_flush AFTER INSERT OR UPDATE OR DELETE ON %s '
                       'FOR EACH STATEMENT EXECUTE FUNCTION log_flush(%L)', tbl, d);
END
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION attach_log(regclass, text, text) FROM PUBLIC;

-- +goose Down
DROP FUNCTION attach_log(regclass, text, text);
DROP FUNCTION log_flush();
DROP TABLE log;
DROP TABLE log_set;
DROP TYPE log_set_kind;
DROP TYPE log_domain;
REVOKE USAGE ON SCHEMA public FROM service;
DROP COLLATION ci;
