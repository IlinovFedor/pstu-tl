-- Общая часть: коллация, лог и его триггеры. Роли migrator и service создаёт init-скрипт,
-- миграции катит migrator и владеет всеми объектами. См. docs/adr/0004
--
-- Лог: каждая таблица домена несёт триггеры log_touch, они помечают сущность изменённой в LogSet. В конце
-- LogSet отложенный триггер log_close снимает итоговый снимок сущности. Снимок домена d даёт
-- snapshot_<d>(id) -> jsonb, его создаёт миграция сущности

-- +goose Up
-- ci: сравнение имён без учёта регистра (ks-level2), ё = е, прочая диакритика различается (й не равно и).
-- С rules ICU не берёт силу сравнения из локали, поэтому [strength 2] повторён в правилах (ADR 0002)
CREATE COLLATION ci (provider = icu, locale = 'und-u-ks-level2', rules = '[strength 2] &е=ё &Е=Ё',
                     deterministic = false);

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

-- снимок целой бизнес-сущности до и после одного LogSet: один лог на сущность в LogSet. Пока LogSet не
-- закрыт, prev и new у его логов NULL
CREATE TABLE log (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    log_set_id uuid       NOT NULL REFERENCES log_set (id),
    domain     log_domain NOT NULL,
    entity_id  uuid       NOT NULL,
    prev       jsonb,
    new        jsonb,
    UNIQUE (log_set_id, domain, entity_id)
);
CREATE INDEX ON log (entity_id, id);

GRANT SELECT, INSERT ON log_set TO service;
GRANT SELECT ON log TO service;

-- +goose StatementBegin
-- log_touch AFTER STATEMENT на таблице домена TG_ARGV[0] с колонкой id: помечает изменённые запросом сущности
-- в текущем LogSet. Строки запроса - таблица переходов rows (NEW TABLE у INSERT и UPDATE, OLD TABLE у DELETE);
-- таблицы переходов нельзя повесить на триггер с несколькими событиями, поэтому у таблицы три триггера
-- log_touch_insert/update/delete. Снимок снимет log_close в конце LogSet. У связок записи своя функция
-- с record_id (00012_record)
CREATE FUNCTION log_touch() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS
$$
DECLARE
    ls uuid := nullif(current_setting('app.log_set_id', true), '')::uuid;
    d  log_domain := TG_ARGV[0];
BEGIN
    IF ls IS NULL THEN
        IF EXISTS (SELECT FROM rows) THEN
            RAISE EXCEPTION 'write to % outside of LogSet: app.log_set_id is not set', TG_TABLE_NAME;
        END IF;
        RETURN NULL;
    END IF;
    INSERT INTO log (log_set_id, domain, entity_id)
    SELECT DISTINCT ls, d, r.id FROM rows r
    WHERE NOT EXISTS (SELECT FROM log l WHERE l.log_set_id = ls AND l.domain = d AND l.entity_id = r.id);
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- log_close закрывает все логи LogSet: new = снимок сущности сейчас (snapshot_<домен>), prev = new её
-- предыдущего лога. Мимо лога сущность не изменить, поэтому предыдущий new - её состояние до этого LogSet;
-- нет предыдущего - создание. Отложенный триггер срабатывает при COMMIT или раньше, когда WithLogSet в конце
-- LogSet делает SET CONSTRAINTS log_close IMMEDIATE. Срабатывает на каждый лог, но закрывает все логи LogSet
-- одним запросом на домен при первом срабатывании, остальные находят свой лог закрытым
CREATE FUNCTION log_close() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS
$$
DECLARE
    d log_domain;
BEGIN
    IF (SELECT l.new FROM log l WHERE l.id = NEW.id) IS NOT NULL THEN
        RETURN NULL;
    END IF;
    FOR d IN SELECT DISTINCT l.domain FROM log l WHERE l.log_set_id = NEW.log_set_id AND l.new IS NULL LOOP
        EXECUTE format($q$
            UPDATE log l
            SET new  = %I(l.entity_id),
                prev = (SELECT p.new FROM log p
                        WHERE p.entity_id = l.entity_id AND p.domain = l.domain AND p.id < l.id
                        ORDER BY p.id DESC LIMIT 1)
            WHERE l.log_set_id = $1 AND l.domain = $2 AND l.new IS NULL$q$, 'snapshot_' || d)
            USING NEW.log_set_id, d;
    END LOOP;
    IF EXISTS (SELECT FROM log l WHERE l.log_set_id = NEW.log_set_id AND l.new IS NULL) THEN
        RAISE EXCEPTION 'LogSet %: entity of an open log not found', NEW.log_set_id;
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER log_close AFTER INSERT ON log DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION log_close();

-- +goose Down
DROP TABLE log;
DROP FUNCTION log_close();
DROP FUNCTION log_touch();
DROP TABLE log_set;
DROP TYPE log_set_kind;
DROP TYPE log_domain;
REVOKE USAGE ON SCHEMA public FROM service;
DROP COLLATION ci;
