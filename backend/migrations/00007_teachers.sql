-- Преподаватели, models.Teacher; связь пользователя с преподавателем

-- +goose Up

CREATE TABLE teachers (
    id            uuid         PRIMARY KEY,
    name          text         NOT NULL CHECK (name <> '' AND name = lower(btrim(name))), -- не уникально: тёзки
    department_id uuid         NOT NULL REFERENCES departments (id) ON DELETE RESTRICT,
    job           teacher_job  NOT NULL,
    wage          numeric(3,2) NOT NULL CHECK (wage IN (0.25, 0.5, 1.0)), -- ставка
    deleted_at    timestamptz  NULL
);

-- преподаватели кафедры
CREATE INDEX teachers_department_id_idx ON teachers (department_id);

-- +goose StatementBegin
-- teacher_state состояние преподавателя в форме TeacherData, ставка числом без хвостовых нулей (0.5, 1);
-- NULL, если преподавателя нет
CREATE FUNCTION teacher_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object(
    'name', t.name,
    'department_id', t.department_id,
    'job', t.job,
    'wage', trim_scale(t.wage),
    'deleted_at', t.deleted_at
)
FROM teachers t
WHERE t.id = teacher_state.id
$$;
-- +goose StatementEnd

CREATE TABLE teacher_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES teachers (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - преподаватель создан в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX teacher_logs_entity_id_log_set_id_idx ON teacher_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON teachers
    FOR EACH ROW EXECUTE FUNCTION log_before('teacher_logs', 'teacher_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON teachers
    FOR EACH ROW EXECUTE FUNCTION log_after('teacher_logs', 'teacher_state', 'id');

-- Пользователь, связанный с преподавателем (колонка из 00004)
ALTER TABLE users
    ADD CONSTRAINT users_associated_teacher_id_fkey FOREIGN KEY (associated_teacher_id) REFERENCES teachers (id) ON DELETE RESTRICT;

-- пользователи преподавателя
CREATE INDEX users_associated_teacher_id_idx ON users (associated_teacher_id);

-- +goose Down

DROP INDEX users_associated_teacher_id_idx;
ALTER TABLE users DROP CONSTRAINT users_associated_teacher_id_fkey;
DROP TABLE teacher_logs;
DROP TABLE teachers;
DROP FUNCTION teacher_state(uuid);
