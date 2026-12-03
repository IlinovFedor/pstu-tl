-- Группы студентов и аспирантов, models.Group.
-- Заполнен ровно один блок полей: у postgraduate - кафедра и СНР, у остальных типов - факультет и номер

-- +goose Up

CREATE TABLE groups (
    id                 uuid        PRIMARY KEY,
    specialization_id  uuid        NOT NULL REFERENCES specializations (id) ON DELETE RESTRICT, -- у аспирантов программа
    year_of_enrollment integer     NOT NULL CHECK (year_of_enrollment BETWEEN 1000 AND 9999), -- четыре цифры (2021)
    group_type         group_type  NOT NULL,
    faculty_id         uuid        NULL REFERENCES faculties (id) ON DELETE RESTRICT, -- студенты
    sequence_number    integer     NULL,                                              -- студенты
    department_id      uuid        NULL REFERENCES departments (id) ON DELETE RESTRICT, -- аспиранты
    snr                text        NULL,                                                -- аспиранты
    deleted_at         timestamptz NULL,
    CONSTRAINT groups_fields_check CHECK (
        CASE
            WHEN group_type = 'postgraduate' THEN
                faculty_id IS NULL AND sequence_number IS NULL
                AND department_id IS NOT NULL AND snr IS NOT NULL AND snr <> '' AND snr = btrim(snr)
            ELSE
                department_id IS NULL AND snr IS NULL
                AND faculty_id IS NOT NULL AND sequence_number IS NOT NULL AND sequence_number > 0
        END
    )
);

-- Ключи upsert, полные по удалённым. Студенты: (факультет, специальность, год, номер, тип)
CREATE UNIQUE INDEX groups_student_key ON groups (faculty_id, specialization_id, year_of_enrollment, sequence_number, group_type)
    WHERE group_type <> 'postgraduate';
-- Аспиранты: (программа, кафедра, СНР, год набора)
CREATE UNIQUE INDEX groups_postgraduate_key ON groups (specialization_id, department_id, snr, year_of_enrollment)
    WHERE group_type = 'postgraduate';

-- +goose StatementBegin
-- group_state состояние группы в форме GroupData: student или postgraduate - объект, другой блок null;
-- NULL, если группы нет
CREATE FUNCTION group_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object(
    'specialization_id', g.specialization_id,
    'year_of_enrollment', g.year_of_enrollment,
    'group_type', g.group_type,
    'student', CASE WHEN g.group_type <> 'postgraduate' THEN
        jsonb_build_object('faculty_id', g.faculty_id, 'sequence_number', g.sequence_number)
    END,
    'postgraduate', CASE WHEN g.group_type = 'postgraduate' THEN
        jsonb_build_object('department_id', g.department_id, 'snr', g.snr)
    END,
    'deleted_at', g.deleted_at
)
FROM groups g
WHERE g.id = group_state.id
$$;
-- +goose StatementEnd

CREATE TABLE group_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES groups (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - группа создана в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX group_logs_entity_id_log_set_id_idx ON group_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON groups
    FOR EACH ROW EXECUTE FUNCTION log_before('group_logs', 'group_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON groups
    FOR EACH ROW EXECUTE FUNCTION log_after('group_logs', 'group_state', 'id');

-- +goose Down

DROP TABLE group_logs;
DROP TABLE groups;
DROP FUNCTION group_state(uuid);
