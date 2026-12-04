-- name: InsertGroup :exec
INSERT INTO "group" (id, specialization_id, year_of_enrollment, group_type, faculty_id, sequence_number,
                     department_id, snr, deleted_at)
VALUES (@id, @specialization_id, @year_of_enrollment, @group_type, @faculty_id, @sequence_number,
        @department_id, @snr, @deleted_at);

-- name: GetGroup :one
SELECT * FROM "group" WHERE id = @id;

-- name: GetGroups :many
SELECT * FROM "group" WHERE @show_deleted::bool OR deleted_at IS NULL ORDER BY id;

-- name: GetGroupsByIDs :many
SELECT * FROM "group" WHERE id = ANY(@ids::uuid[]) AND (@show_deleted::bool OR deleted_at IS NULL) ORDER BY id;

-- name: GetGroupStates :many
SELECT * FROM "group" WHERE id = ANY(@ids::uuid[]);

-- name: SetGroupStates :exec
-- states - jsonb-массив строк group
UPDATE "group" t SET specialization_id = s.specialization_id, year_of_enrollment = s.year_of_enrollment,
    group_type = s.group_type, faculty_id = s.faculty_id, sequence_number = s.sequence_number,
    department_id = s.department_id, snr = s.snr, deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::"group", @states::jsonb) s
WHERE t.id = s.id;

-- name: UpsertGroups :many
-- groups - jsonb-массив строк group (id и поля ключа). Ключ студентов и аспирантов один: все колонки, кроме id и
-- deleted_at, с IS NOT DISTINCT FROM (поля чужого вида NULL). Семантика как у UpsertFaculties (ADR 0002)
WITH input AS (
    SELECT r.id, r.specialization_id, r.year_of_enrollment, r.group_type, r.faculty_id, r.sequence_number,
           r.department_id, r.snr, r.ord
    FROM jsonb_populate_recordset(NULL::"group", @groups::jsonb) WITH ORDINALITY AS r(id, specialization_id,
        year_of_enrollment, group_type, faculty_id, sequence_number, department_id, snr, deleted_at, ord)
), fresh AS (
    SELECT DISTINCT ON (specialization_id, year_of_enrollment, group_type, faculty_id, sequence_number,
                        department_id, snr)
           id, specialization_id, year_of_enrollment, group_type, faculty_id, sequence_number, department_id, snr
    FROM input
    ORDER BY specialization_id, year_of_enrollment, group_type, faculty_id, sequence_number, department_id, snr, ord
), ins AS (
    INSERT INTO "group" (id, specialization_id, year_of_enrollment, group_type, faculty_id, sequence_number,
                         department_id, snr)
    SELECT f.id, f.specialization_id, f.year_of_enrollment, f.group_type, f.faculty_id, f.sequence_number,
           f.department_id, f.snr
    FROM fresh f
    WHERE NOT EXISTS (
        SELECT FROM "group" t
        WHERE t.specialization_id = f.specialization_id AND t.year_of_enrollment = f.year_of_enrollment
          AND t.group_type = f.group_type AND t.faculty_id IS NOT DISTINCT FROM f.faculty_id
          AND t.sequence_number IS NOT DISTINCT FROM f.sequence_number
          AND t.department_id IS NOT DISTINCT FROM f.department_id AND t.snr IS NOT DISTINCT FROM f.snr)
    RETURNING id, specialization_id, year_of_enrollment, group_type, faculty_id, sequence_number, department_id,
        snr, deleted_at
), res AS (
    UPDATE "group" t SET deleted_at = NULL
    FROM fresh f
    WHERE t.deleted_at IS NOT NULL
      AND t.specialization_id = f.specialization_id AND t.year_of_enrollment = f.year_of_enrollment
      AND t.group_type = f.group_type AND t.faculty_id IS NOT DISTINCT FROM f.faculty_id
      AND t.sequence_number IS NOT DISTINCT FROM f.sequence_number
      AND t.department_id IS NOT DISTINCT FROM f.department_id AND t.snr IS NOT DISTINCT FROM f.snr
    RETURNING t.id, t.specialization_id, t.year_of_enrollment, t.group_type, t.faculty_id, t.sequence_number,
        t.department_id, t.snr, t.deleted_at
), found AS (
    SELECT t.id, t.specialization_id, t.year_of_enrollment, t.group_type, t.faculty_id, t.sequence_number,
           t.department_id, t.snr, t.deleted_at
    FROM "group" t
    WHERE t.deleted_at IS NULL AND EXISTS (
        SELECT FROM fresh f
        WHERE t.specialization_id = f.specialization_id AND t.year_of_enrollment = f.year_of_enrollment
          AND t.group_type = f.group_type AND t.faculty_id IS NOT DISTINCT FROM f.faculty_id
          AND t.sequence_number IS NOT DISTINCT FROM f.sequence_number
          AND t.department_id IS NOT DISTINCT FROM f.department_id AND t.snr IS NOT DISTINCT FROM f.snr)
)
SELECT x.id, x.specialization_id, x.year_of_enrollment, x.group_type, x.faculty_id, x.sequence_number,
       x.department_id, x.snr, x.deleted_at
FROM input i
JOIN (SELECT * FROM ins UNION ALL SELECT * FROM res UNION ALL SELECT * FROM found) x
    ON x.specialization_id = i.specialization_id AND x.year_of_enrollment = i.year_of_enrollment
   AND x.group_type = i.group_type AND x.faculty_id IS NOT DISTINCT FROM i.faculty_id
   AND x.sequence_number IS NOT DISTINCT FROM i.sequence_number
   AND x.department_id IS NOT DISTINCT FROM i.department_id AND x.snr IS NOT DISTINCT FROM i.snr
ORDER BY i.ord;
