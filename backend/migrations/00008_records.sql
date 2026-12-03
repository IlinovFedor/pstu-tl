-- Записи (строки шахматки), models.Record. Группы и назначения преподавателей - дочерние таблицы
-- с порядком position; их триггеры пишут в лог записи, так что правка записи вместе с заменой
-- групп и преподавателей в одном LogSet даёт один лог

-- +goose Up

CREATE TABLE records (
    id            uuid        PRIMARY KEY,
    year_id       uuid        NOT NULL REFERENCES years (id) ON DELETE RESTRICT,
    term          smallint    NOT NULL CHECK (term BETWEEN 1 AND 2),
    discipline_id uuid        NOT NULL REFERENCES disciplines (id) ON DELETE RESTRICT,
    students      integer     NOT NULL CHECK (students >= 0),
    record_type   record_type NOT NULL,
    hours         integer     NOT NULL CHECK (hours >= 0),
    stream        integer     NULL CHECK (stream >= 0), -- № потока; NULL - не задан
    classroom_id  uuid        NULL REFERENCES classrooms (id) ON DELETE RESTRICT,
    requirements  smallint    NOT NULL CHECK (requirements BETWEEN 0 AND 7), -- битовая маска ClassroomRequirements
    comment       text        NOT NULL DEFAULT '',
    before_week1  integer     NOT NULL CHECK (before_week1 >= 0),
    before_week2  integer     NOT NULL CHECK (before_week2 >= 0),
    after_week1   integer     NOT NULL CHECK (after_week1 >= 0),
    after_week2   integer     NOT NULL CHECK (after_week2 >= 0),
    flagged       boolean     NOT NULL DEFAULT false,
    deleted_at    timestamptz NULL
);

CREATE INDEX records_year_id_idx ON records (year_id);
CREATE INDEX records_discipline_id_idx ON records (discipline_id);
CREATE INDEX records_classroom_id_idx ON records (classroom_id);

-- Ссылка на запись не DEFERRABLE: дочернюю строку раньше записи всё равно не вставить (log_after
-- не найдёт состояния записи), а замена детей DELETE + INSERT саму запись не трогает.
-- Порядок position задаёт репозиторий, PK немедленный: замена идёт DELETE + INSERT, не сдвигом
CREATE TABLE record_groups (
    record_id uuid     NOT NULL REFERENCES records (id),
    position  smallint NOT NULL CHECK (position >= 0),
    group_id  uuid     NOT NULL REFERENCES groups (id) ON DELETE RESTRICT,
    subgroup  smallint NOT NULL CHECK (subgroup BETWEEN 0 AND 2), -- 0 - обе, 1 - первая, 2 - вторая
    PRIMARY KEY (record_id, position)
);

CREATE INDEX record_groups_group_id_idx ON record_groups (group_id);

-- Один преподаватель может встречаться в записи дважды (обычные часы и доп. нагрузка)
CREATE TABLE record_teachers (
    record_id  uuid     NOT NULL REFERENCES records (id),
    position   smallint NOT NULL CHECK (position >= 0),
    teacher_id uuid     NOT NULL REFERENCES teachers (id) ON DELETE RESTRICT,
    hours      integer  NOT NULL CHECK (hours >= 0), -- доп. нагрузка тоже: в состоянии часы, не дельта
    is_extra   boolean  NOT NULL DEFAULT false,
    PRIMARY KEY (record_id, position)
);

CREATE INDEX record_teachers_teacher_id_idx ON record_teachers (teacher_id);

-- +goose StatementBegin
-- record_state состояние записи в форме RecordData, группы и преподаватели по position
-- (пустые - []); NULL, если записи нет
CREATE FUNCTION record_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object(
    'term', r.term,
    'discipline_id', r.discipline_id,
    'groups', COALESCE((
        SELECT jsonb_agg(jsonb_build_object('group_id', g.group_id, 'subgroup', g.subgroup) ORDER BY g.position)
        FROM record_groups g
        WHERE g.record_id = r.id
    ), '[]'::jsonb),
    'students', r.students,
    'record_type', r.record_type,
    'hours', r.hours,
    'stream', r.stream,
    'classroom_id', r.classroom_id,
    'requirements', r.requirements,
    'comment', r.comment,
    'before_week1', r.before_week1,
    'before_week2', r.before_week2,
    'after_week1', r.after_week1,
    'after_week2', r.after_week2,
    'teachers', COALESCE((
        SELECT jsonb_agg(jsonb_build_object('teacher_id', t.teacher_id, 'hours', t.hours, 'is_extra', t.is_extra)
                         ORDER BY t.position)
        FROM record_teachers t
        WHERE t.record_id = r.id
    ), '[]'::jsonb),
    'flagged', r.flagged,
    'deleted_at', r.deleted_at
)
FROM records r
WHERE r.id = record_state.id
$$;
-- +goose StatementEnd

CREATE TABLE record_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES records (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - запись создана в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX record_logs_entity_id_log_set_id_idx ON record_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON records
    FOR EACH ROW EXECUTE FUNCTION log_before('record_logs', 'record_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON records
    FOR EACH ROW EXECUTE FUNCTION log_after('record_logs', 'record_state', 'id');

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON record_groups
    FOR EACH ROW EXECUTE FUNCTION log_before('record_logs', 'record_state', 'record_id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON record_groups
    FOR EACH ROW EXECUTE FUNCTION log_after('record_logs', 'record_state', 'record_id');

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON record_teachers
    FOR EACH ROW EXECUTE FUNCTION log_before('record_logs', 'record_state', 'record_id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON record_teachers
    FOR EACH ROW EXECUTE FUNCTION log_after('record_logs', 'record_state', 'record_id');

-- +goose Down

DROP TABLE record_logs;
DROP TABLE record_teachers;
DROP TABLE record_groups;
DROP TABLE records;
DROP FUNCTION record_state(uuid);
