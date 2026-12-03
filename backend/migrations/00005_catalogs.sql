-- Справочники с именем: факультеты, кафедры, дисциплины, специальности, корпуса, аудитории (models.*Data).
-- Имена нормализует приложение (lower + trim), БД это проверяет. Уникальность полная, включая удалённые:
-- upsert (INSERT ... ON CONFLICT DO NOTHING) находит и удалённую сущность

-- +goose Up

-- Факультеты, models.Faculty

CREATE TABLE faculties (
    id         uuid        PRIMARY KEY,
    name       text        NOT NULL UNIQUE CHECK (name <> '' AND name = lower(btrim(name))),
    deleted_at timestamptz NULL
);

-- +goose StatementBegin
-- faculty_state состояние факультета в форме FacultyData; NULL, если факультета нет
CREATE FUNCTION faculty_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object('name', f.name, 'deleted_at', f.deleted_at)
FROM faculties f
WHERE f.id = faculty_state.id
$$;
-- +goose StatementEnd

CREATE TABLE faculty_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES faculties (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - факультет создан в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX faculty_logs_entity_id_log_set_id_idx ON faculty_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON faculties
    FOR EACH ROW EXECUTE FUNCTION log_before('faculty_logs', 'faculty_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON faculties
    FOR EACH ROW EXECUTE FUNCTION log_after('faculty_logs', 'faculty_state', 'id');

-- Кафедры, models.Department: кафедра преподавателя и группы аспирантов

CREATE TABLE departments (
    id         uuid        PRIMARY KEY,
    name       text        NOT NULL UNIQUE CHECK (name <> '' AND name = lower(btrim(name))),
    deleted_at timestamptz NULL
);

-- +goose StatementBegin
-- department_state состояние кафедры в форме DepartmentData; NULL, если кафедры нет
CREATE FUNCTION department_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object('name', d.name, 'deleted_at', d.deleted_at)
FROM departments d
WHERE d.id = department_state.id
$$;
-- +goose StatementEnd

CREATE TABLE department_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES departments (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - кафедра создана в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX department_logs_entity_id_log_set_id_idx ON department_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON departments
    FOR EACH ROW EXECUTE FUNCTION log_before('department_logs', 'department_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON departments
    FOR EACH ROW EXECUTE FUNCTION log_after('department_logs', 'department_state', 'id');

-- Дисциплины, models.Discipline

CREATE TABLE disciplines (
    id         uuid        PRIMARY KEY,
    name       text        NOT NULL UNIQUE CHECK (name <> '' AND name = lower(btrim(name))),
    deleted_at timestamptz NULL
);

-- +goose StatementBegin
-- discipline_state состояние дисциплины в форме DisciplineData; NULL, если дисциплины нет
CREATE FUNCTION discipline_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object('name', d.name, 'deleted_at', d.deleted_at)
FROM disciplines d
WHERE d.id = discipline_state.id
$$;
-- +goose StatementEnd

CREATE TABLE discipline_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES disciplines (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - дисциплина создана в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX discipline_logs_entity_id_log_set_id_idx ON discipline_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON disciplines
    FOR EACH ROW EXECUTE FUNCTION log_before('discipline_logs', 'discipline_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON disciplines
    FOR EACH ROW EXECUTE FUNCTION log_after('discipline_logs', 'discipline_state', 'id');

-- Специальности, models.Specialization; у аспирантов - программы

CREATE TABLE specializations (
    id         uuid        PRIMARY KEY,
    name       text        NOT NULL UNIQUE CHECK (name <> '' AND name = lower(btrim(name))),
    deleted_at timestamptz NULL
);

-- +goose StatementBegin
-- specialization_state состояние специальности в форме SpecializationData; NULL, если специальности нет
CREATE FUNCTION specialization_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object('name', s.name, 'deleted_at', s.deleted_at)
FROM specializations s
WHERE s.id = specialization_state.id
$$;
-- +goose StatementEnd

CREATE TABLE specialization_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES specializations (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - специальность создана в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX specialization_logs_entity_id_log_set_id_idx ON specialization_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON specializations
    FOR EACH ROW EXECUTE FUNCTION log_before('specialization_logs', 'specialization_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON specializations
    FOR EACH ROW EXECUTE FUNCTION log_after('specialization_logs', 'specialization_state', 'id');

-- Корпуса, models.Building

CREATE TABLE buildings (
    id         uuid        PRIMARY KEY,
    name       text        NOT NULL UNIQUE CHECK (name <> '' AND name = lower(btrim(name))),
    deleted_at timestamptz NULL
);

-- +goose StatementBegin
-- building_state состояние корпуса в форме BuildingData; NULL, если корпуса нет
CREATE FUNCTION building_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object('name', b.name, 'deleted_at', b.deleted_at)
FROM buildings b
WHERE b.id = building_state.id
$$;
-- +goose StatementEnd

CREATE TABLE building_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES buildings (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - корпус создан в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX building_logs_entity_id_log_set_id_idx ON building_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON buildings
    FOR EACH ROW EXECUTE FUNCTION log_before('building_logs', 'building_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON buildings
    FOR EACH ROW EXECUTE FUNCTION log_after('building_logs', 'building_state', 'id');

-- Аудитории, models.Classroom: имя уникально внутри корпуса

CREATE TABLE classrooms (
    id          uuid        PRIMARY KEY,
    name        text        NOT NULL CHECK (name <> '' AND name = lower(btrim(name))),
    building_id uuid        NOT NULL REFERENCES buildings (id) ON DELETE RESTRICT,
    deleted_at  timestamptz NULL,
    UNIQUE (building_id, name) -- ключ upsert, он же индекс аудиторий корпуса
);

-- +goose StatementBegin
-- classroom_state состояние аудитории в форме ClassroomData; NULL, если аудитории нет
CREATE FUNCTION classroom_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object('name', c.name, 'building_id', c.building_id, 'deleted_at', c.deleted_at)
FROM classrooms c
WHERE c.id = classroom_state.id
$$;
-- +goose StatementEnd

CREATE TABLE classroom_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES classrooms (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - аудитория создана в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX classroom_logs_entity_id_log_set_id_idx ON classroom_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON classrooms
    FOR EACH ROW EXECUTE FUNCTION log_before('classroom_logs', 'classroom_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON classrooms
    FOR EACH ROW EXECUTE FUNCTION log_after('classroom_logs', 'classroom_state', 'id');

-- +goose Down

DROP TABLE classroom_logs;
DROP TABLE classrooms;
DROP FUNCTION classroom_state(uuid);

DROP TABLE building_logs;
DROP TABLE buildings;
DROP FUNCTION building_state(uuid);

DROP TABLE specialization_logs;
DROP TABLE specializations;
DROP FUNCTION specialization_state(uuid);

DROP TABLE discipline_logs;
DROP TABLE disciplines;
DROP FUNCTION discipline_state(uuid);

DROP TABLE department_logs;
DROP TABLE departments;
DROP FUNCTION department_state(uuid);

DROP TABLE faculty_logs;
DROP TABLE faculties;
DROP FUNCTION faculty_state(uuid);
