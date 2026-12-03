-- LogSet и общие триггеры логов, см. docs/adr/0001-log-logset-history.md
--
-- Логи пишут триггеры на таблицах состояния. Текущий LogSet задаёт Transactor.WithLogSet:
--   INSERT INTO log_sets ...; SET LOCAL app.log_set_id = '<id>';
-- Без него любая запись в таблицу состояния падает. Несколько записей одной сущности в одном LogSet
-- сливаются в один лог: prev - состояние до первой записи (NULL - сущность создана), new - после последней.
--
-- Подключение домена. Нужны таблица логов и функция состояния:
--   CREATE TABLE teacher_logs (
--       log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
--       entity_id  uuid  NOT NULL REFERENCES teachers (id) DEFERRABLE INITIALLY DEFERRED,
--       prev       jsonb NULL,
--       new        jsonb NOT NULL,
--       PRIMARY KEY (log_set_id, entity_id)
--   );
--   CREATE INDEX teacher_logs_entity_id_log_set_id_idx ON teacher_logs (entity_id, log_set_id);
--   -- teacher_state(id uuid) RETURNS jsonb: состояние в форме TeacherData, NULL если сущности нет
--
-- Триггеры, аргументы: таблица логов, функция состояния, колонка строки с id сущности:
--   CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON teachers
--       FOR EACH ROW EXECUTE FUNCTION log_before('teacher_logs', 'teacher_state', 'id');
--   CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON teachers
--       FOR EACH ROW EXECUTE FUNCTION log_after('teacher_logs', 'teacher_state', 'id');
-- Дочерние таблицы пишут в лог родителя, id берётся из колонки ссылки:
--   CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON record_groups
--       FOR EACH ROW EXECUTE FUNCTION log_before('record_logs', 'record_state', 'record_id');
--   CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON record_groups
--       FOR EACH ROW EXECUTE FUNCTION log_after('record_logs', 'record_state', 'record_id');
-- Набор событий у обоих триггеров должен совпадать. Жёсткое удаление сущности основной таблицы
-- падает в log_after: состояния после него нет. TRUNCATE триггеры не вызывает.

-- +goose Up

CREATE TABLE log_sets (
    id                 uuid         PRIMARY KEY,
    actor_id           uuid         NOT NULL, -- FK на users в 00004
    kind               log_set_kind NOT NULL,
    year_id            uuid         NULL,     -- FK на years в 00003; NULL у справочников
    reverts_log_set_id uuid         NULL REFERENCES log_sets (id)
);

-- лента операций года и справочников (year_id IS NULL) от новых к старым
CREATE INDEX log_sets_year_id_id_idx ON log_sets (year_id, id DESC);

-- +goose StatementBegin
-- current_log_set_id текущий LogSet из app.log_set_id; без него исключение: запись мимо лога невозможна.
-- После ROLLBACK TO SAVEPOINT переменная может остаться пустой строкой, это тоже «не задан»
CREATE FUNCTION current_log_set_id() RETURNS uuid
    LANGUAGE plpgsql AS
$$
DECLARE
    v text := current_setting('app.log_set_id', true);
BEGIN
    IF v IS NULL OR v = '' THEN
        RAISE EXCEPTION 'запись вне LogSet: не задан app.log_set_id';
    END IF;
    RETURN v::uuid;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- log_entity_ids id сущностей, затронутых строкой: из OLD и NEW по колонке col, без NULL и повторов.
-- Колонку читает динамический SQL, так что опечатка в имени колонки - ошибка, а не тихий пропуск лога
CREATE FUNCTION log_entity_ids(op text, col text, old_row anyelement, new_row anyelement) RETURNS uuid[]
    LANGUAGE plpgsql AS
$$
DECLARE
    old_id uuid;
    new_id uuid;
BEGIN
    IF op <> 'INSERT' THEN
        EXECUTE format('SELECT ($1).%I', col) INTO old_id USING old_row;
    END IF;
    IF op <> 'DELETE' THEN
        EXECUTE format('SELECT ($1).%I', col) INTO new_id USING new_row;
    END IF;
    IF old_id IS NULL OR old_id = new_id THEN
        RETURN array_remove(ARRAY[new_id], NULL);
    END IF;
    RETURN array_remove(ARRAY[old_id, new_id], NULL);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- log_before BEFORE-триггер: запоминает prev. Если сущность уже есть и лога в текущем LogSet ещё нет,
-- вставляет лог prev = new = состояние до изменения (new уточнит log_after). Если сущности нет
-- (создание), ничего не пишет: лог с prev NULL вставит log_after. Поэтому INSERT ... ON CONFLICT DO NOTHING,
-- не вставивший строку, лога не оставляет.
-- TG_ARGV: [0] таблица логов, [1] функция состояния, [2] колонка строки с id сущности
CREATE FUNCTION log_before() RETURNS trigger
    LANGUAGE plpgsql AS
$$
DECLARE
    log_set_id uuid := current_log_set_id();
    entity_id  uuid;
    has_log    boolean;
BEGIN
    IF TG_NARGS <> 3 THEN
        RAISE EXCEPTION 'log_before на %: нужны аргументы (таблица логов, функция состояния, колонка id)', TG_TABLE_NAME;
    END IF;
    FOREACH entity_id IN ARRAY log_entity_ids(TG_OP, TG_ARGV[2], OLD, NEW) LOOP
        EXECUTE format('SELECT EXISTS (SELECT 1 FROM %I WHERE log_set_id = $1 AND entity_id = $2)', TG_ARGV[0])
            INTO has_log USING log_set_id, entity_id;
        CONTINUE WHEN has_log;
        EXECUTE format(
            'INSERT INTO %I (log_set_id, entity_id, prev, new)
             SELECT $1, $2, s.state, s.state FROM (SELECT %I($2) AS state) s WHERE s.state IS NOT NULL',
            TG_ARGV[0], TG_ARGV[1])
            USING log_set_id, entity_id;
    END LOOP;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- log_after AFTER-триггер: ставит логу new = состояние после изменения. Если лога нет (сущность создана
-- в этом LogSet), вставляет его с prev NULL. Аргументы те же, что у log_before
CREATE FUNCTION log_after() RETURNS trigger
    LANGUAGE plpgsql AS
$$
DECLARE
    log_set_id uuid := current_log_set_id();
    entity_id  uuid;
    state      jsonb;
BEGIN
    IF TG_NARGS <> 3 THEN
        RAISE EXCEPTION 'log_after на %: нужны аргументы (таблица логов, функция состояния, колонка id)', TG_TABLE_NAME;
    END IF;
    FOREACH entity_id IN ARRAY log_entity_ids(TG_OP, TG_ARGV[2], OLD, NEW) LOOP
        EXECUTE format('SELECT %I($1)', TG_ARGV[1]) INTO state USING entity_id;
        IF state IS NULL THEN
            RAISE EXCEPTION 'у % нет состояния после % на %: жёсткое удаление запрещено', entity_id, TG_OP, TG_TABLE_NAME;
        END IF;
        EXECUTE format(
            'INSERT INTO %I (log_set_id, entity_id, prev, new) VALUES ($1, $2, NULL, $3)
             ON CONFLICT (log_set_id, entity_id) DO UPDATE SET new = EXCLUDED.new',
            TG_ARGV[0])
            USING log_set_id, entity_id, state;
    END LOOP;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose Down

DROP FUNCTION log_after();
DROP FUNCTION log_before();
DROP FUNCTION log_entity_ids(text, text, anyelement, anyelement);
DROP FUNCTION current_log_set_id();
DROP TABLE log_sets;
