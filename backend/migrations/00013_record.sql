-- Запись (строка шахматки) и её связки с группами и преподавателями. Связки - часть домена record:
-- их триггеры помечают изменённой запись, а снимок записи включает связки. В снимке преподаватель - id
-- пользователя (teacher_id), а не строки состава года

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'record';

CREATE TYPE term AS ENUM ('first', 'second');

CREATE TYPE record_type AS ENUM (
    'lecture', 'practice', 'ksr', 'lab', 'exam', 'pass', 'diff_pass', 'course_work', 'course_project',
    'control_work', 'study_practice', 'industrial_practice', 'pre_graduate_practice', 'thesis', 'gek',
    'state_exam', 'thesis_review'
);

CREATE TYPE classroom_requirement AS ENUM ('interactive_board', 'multimedia', 'marker_board');

CREATE TYPE subgroup AS ENUM ('both', 'first', 'second');

CREATE TABLE record (
    id            uuid PRIMARY KEY,
    year_id       uuid                    NOT NULL REFERENCES year (id),
    term          term                    NOT NULL,
    discipline_id uuid                    NOT NULL REFERENCES discipline (id),
    subgroup      subgroup                NOT NULL,
    students      int                     NOT NULL,
    record_type   record_type             NOT NULL,
    hours         int                     NOT NULL,
    stream        int,
    classroom_id  uuid REFERENCES classroom (id),
    requirements  classroom_requirement[] NOT NULL DEFAULT '{}',
    comment       text                    NOT NULL DEFAULT '',
    before_week1  int                     NOT NULL DEFAULT 0,
    before_week2  int                     NOT NULL DEFAULT 0,
    after_week1   int                     NOT NULL DEFAULT 0,
    after_week2   int                     NOT NULL DEFAULT 0,
    flagged       bool                    NOT NULL DEFAULT false,
    deleted_at    timestamptz
);
CREATE INDEX ON record (year_id);

CREATE TABLE record_group (
    record_id uuid NOT NULL REFERENCES record (id),
    group_id  uuid NOT NULL REFERENCES "group" (id),
    PRIMARY KEY (record_id, group_id)
);
CREATE INDEX ON record_group (group_id);

-- преподаватель - строка состава года записи: репозиторий ищет её по (год записи, пользователь), поэтому
-- человека не из состава года не назначить. is_extra в ключе: у преподавателя в записи могут быть и основные
-- часы, и доп. нагрузка
CREATE TABLE record_teacher (
    record_id       uuid NOT NULL REFERENCES record (id),
    year_teacher_id uuid NOT NULL REFERENCES year_teacher (id),
    is_extra        bool NOT NULL,
    hours           int  NOT NULL,
    PRIMARY KEY (record_id, year_teacher_id, is_extra)
);
CREATE INDEX ON record_teacher (year_teacher_id);

GRANT SELECT, INSERT ON record TO service;
GRANT UPDATE (term, discipline_id, subgroup, students, record_type, hours, stream, classroom_id, requirements, comment,
              before_week1, before_week2, after_week1, after_week2, flagged, deleted_at) ON record TO service;
-- связки удаляются по-настоящему: это не домен, а часть записи
GRANT SELECT, INSERT, DELETE ON record_group, record_teacher TO service;
GRANT UPDATE (hours) ON record_teacher TO service;

-- +goose StatementBegin
CREATE FUNCTION snapshot_record(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT to_jsonb(r) || jsonb_build_object(
        'groups', coalesce((SELECT jsonb_agg(to_jsonb(g) - 'record_id' ORDER BY g.group_id)
                            FROM record_group g WHERE g.record_id = r.id), '[]'),
        'teachers', coalesce((SELECT jsonb_agg(jsonb_build_object('teacher_id', y.user_id, 'is_extra', t.is_extra,
                                                                   'hours', t.hours) ORDER BY y.user_id, t.is_extra)
                              FROM record_teacher t JOIN year_teacher y ON y.id = t.year_teacher_id
                              WHERE t.record_id = r.id), '[]'))
FROM record r
WHERE r.id = $1
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- log_touch_record как log_touch, но для связок: сущность - запись record_id
CREATE FUNCTION log_touch_record() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS
$$
DECLARE
    ls uuid := nullif(current_setting('app.log_set_id', true), '')::uuid;
BEGIN
    IF ls IS NULL THEN
        IF EXISTS (SELECT FROM rows) THEN
            RAISE EXCEPTION 'write to % outside of LogSet: app.log_set_id is not set', TG_TABLE_NAME;
        END IF;
        RETURN NULL;
    END IF;
    INSERT INTO log (log_set_id, domain, entity_id)
    SELECT DISTINCT ls, 'record'::log_domain, r.record_id FROM rows r
    WHERE NOT EXISTS (SELECT FROM log l WHERE l.log_set_id = ls AND l.domain = 'record' AND l.entity_id = r.record_id);
    RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER log_touch_insert AFTER INSERT ON record REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('record');
CREATE TRIGGER log_touch_update AFTER UPDATE ON record REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('record');
CREATE TRIGGER log_touch_delete AFTER DELETE ON record REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('record');
CREATE TRIGGER log_touch_insert AFTER INSERT ON record_group REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch_record();
CREATE TRIGGER log_touch_delete AFTER DELETE ON record_group REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch_record();
CREATE TRIGGER log_touch_insert AFTER INSERT ON record_teacher REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch_record();
CREATE TRIGGER log_touch_update AFTER UPDATE ON record_teacher REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch_record();
CREATE TRIGGER log_touch_delete AFTER DELETE ON record_teacher REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch_record();

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'record';
DROP TABLE record_teacher;
DROP TABLE record_group;
DROP TABLE record;
DROP FUNCTION log_touch_record();
DROP FUNCTION snapshot_record(uuid);
DROP TYPE subgroup;
DROP TYPE classroom_requirement;
DROP TYPE record_type;
DROP TYPE term;
