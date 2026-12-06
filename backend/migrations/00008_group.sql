-- Группа: студенческая (факультет, порядковый номер) или аспирантская (кафедра, СНР). Поля чужого вида NULL,
-- поэтому каждый UNIQUE работает только для своего вида (NULL не равен NULL)

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'group';

CREATE TYPE group_type AS ENUM (
    'bachelor', 'bachelor_part_time', 'bachelor_part_time_accelerated', 'bachelor_evening',
    'bachelor_evening_accelerated', 'specialist', 'master', 'master_part_time', 'master_evening', 'postgraduate'
);

CREATE TABLE "group" (
    id                 uuid PRIMARY KEY,
    specialization_id  uuid       NOT NULL REFERENCES specialization (id),
    year_of_enrollment int        NOT NULL,
    group_type         group_type NOT NULL,
    faculty_id         uuid REFERENCES faculty (id),
    sequence_number    int,
    department_id      uuid REFERENCES department (id),
    snr                text,
    deleted_at         timestamptz,
    CHECK (CASE
               WHEN group_type = 'postgraduate'
                   THEN faculty_id IS NULL AND sequence_number IS NULL AND department_id IS NOT NULL AND snr IS NOT NULL
               ELSE faculty_id IS NOT NULL AND sequence_number IS NOT NULL AND department_id IS NULL AND snr IS NULL
        END),
    UNIQUE (faculty_id, specialization_id, year_of_enrollment, sequence_number, group_type),
    UNIQUE (specialization_id, department_id, snr, year_of_enrollment)
);

GRANT SELECT, INSERT ON "group" TO service;
GRANT UPDATE (specialization_id, year_of_enrollment, group_type, faculty_id, sequence_number,
              department_id, snr, deleted_at) ON "group" TO service;

CREATE FUNCTION snapshot_group(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS 'SELECT to_jsonb(t) FROM "group" t WHERE t.id = $1';

CREATE TRIGGER log_touch_insert AFTER INSERT ON "group" REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('group');
CREATE TRIGGER log_touch_update AFTER UPDATE ON "group" REFERENCING NEW TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('group');
CREATE TRIGGER log_touch_delete AFTER DELETE ON "group" REFERENCING OLD TABLE AS rows
    FOR EACH STATEMENT EXECUTE FUNCTION log_touch('group');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'group';
DROP TABLE "group";
DROP FUNCTION snapshot_group(uuid);
DROP TYPE group_type;
