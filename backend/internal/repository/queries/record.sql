-- name: InsertRecords :exec
-- запись и её связки одним statement'ом: у новой записи один лог (ADR 0004). Входы - jsonb-массивы строк
-- таблиц, разбираются jsonb_to_recordset со списком колонок (jsonb_populate_recordset с этими таблицами sqlc
-- не разбирает, record ещё и псевдотип PG). Вставка в record - главная команда: она выполняется раньше CTE,
-- поэтому лог записи открывается без снимка. FK связок проверяются в конце запроса
WITH g AS (
    INSERT INTO record_group (record_id, group_id, subgroup)
    SELECT p.record_id, p.group_id, p.subgroup
    FROM jsonb_to_recordset(@groups::jsonb) AS p(record_id uuid, group_id uuid, subgroup subgroup)
), t AS (
    INSERT INTO record_teacher (record_id, teacher_id, is_extra, hours)
    SELECT p.record_id, p.teacher_id, p.is_extra, p.hours
    FROM jsonb_to_recordset(@teachers::jsonb) AS p(record_id uuid, teacher_id uuid, is_extra bool, hours int)
)
INSERT INTO record (id, year_id, term, discipline_id, students, record_type, hours, stream, classroom_id,
                    requirements, comment, before_week1, before_week2, after_week1, after_week2, flagged, deleted_at)
SELECT p.id, p.year_id, p.term, p.discipline_id, p.students, p.record_type, p.hours, p.stream, p.classroom_id,
       p.requirements, p.comment, p.before_week1, p.before_week2, p.after_week1, p.after_week2, p.flagged,
       p.deleted_at
FROM jsonb_to_recordset(@records::jsonb) AS p(id uuid, year_id uuid, term term, discipline_id uuid, students int,
                                              record_type record_type, hours int, stream int, classroom_id uuid,
                                              requirements classroom_requirement[], comment text,
                                              before_week1 int, before_week2 int, after_week1 int,
                                              after_week2 int, flagged bool, deleted_at timestamptz);

-- name: SetRecordStates :exec
-- заменяет состояние записей вместе со связками одним statement'ом: один лог на запись. Связки сверяются
-- с новыми строками по ключу и меняются только там, где есть разница; условия идут по индексам связок.
-- jsonb разбирается в каждой части заново: колонки CTE из jsonb_to_recordset sqlc не видит. UPDATE record -
-- главная команда: она выполняется раньше CTE, и снимок prev снимается на первой же строке записи
WITH g_del AS (
    DELETE FROM record_group t
    USING jsonb_to_recordset(@states::jsonb) AS s(id uuid)
    WHERE t.record_id = s.id
      AND NOT EXISTS (SELECT FROM jsonb_to_recordset(@groups::jsonb) AS gs(record_id uuid, group_id uuid, subgroup subgroup)
                      WHERE gs.record_id = t.record_id AND gs.group_id = t.group_id)
), g_upd AS (
    UPDATE record_group t SET subgroup = gs.subgroup
    FROM jsonb_to_recordset(@groups::jsonb) AS gs(record_id uuid, group_id uuid, subgroup subgroup)
    WHERE t.record_id = gs.record_id AND t.group_id = gs.group_id AND t.subgroup <> gs.subgroup
), g_ins AS (
    INSERT INTO record_group (record_id, group_id, subgroup)
    SELECT gs.record_id, gs.group_id, gs.subgroup
    FROM jsonb_to_recordset(@groups::jsonb) AS gs(record_id uuid, group_id uuid, subgroup subgroup)
    WHERE NOT EXISTS (SELECT FROM record_group t WHERE t.record_id = gs.record_id AND t.group_id = gs.group_id)
), t_del AS (
    DELETE FROM record_teacher t
    USING jsonb_to_recordset(@states::jsonb) AS s(id uuid)
    WHERE t.record_id = s.id
      AND NOT EXISTS (SELECT FROM jsonb_to_recordset(@teachers::jsonb) AS ts(record_id uuid, teacher_id uuid, is_extra bool, hours int)
                      WHERE ts.record_id = t.record_id AND ts.teacher_id = t.teacher_id AND ts.is_extra = t.is_extra)
), t_upd AS (
    UPDATE record_teacher t SET hours = ts.hours
    FROM jsonb_to_recordset(@teachers::jsonb) AS ts(record_id uuid, teacher_id uuid, is_extra bool, hours int)
    WHERE t.record_id = ts.record_id AND t.teacher_id = ts.teacher_id AND t.is_extra = ts.is_extra
      AND t.hours <> ts.hours
), t_ins AS (
    INSERT INTO record_teacher (record_id, teacher_id, is_extra, hours)
    SELECT ts.record_id, ts.teacher_id, ts.is_extra, ts.hours
    FROM jsonb_to_recordset(@teachers::jsonb) AS ts(record_id uuid, teacher_id uuid, is_extra bool, hours int)
    WHERE NOT EXISTS (SELECT FROM record_teacher t
                      WHERE t.record_id = ts.record_id AND t.teacher_id = ts.teacher_id AND t.is_extra = ts.is_extra)
)
UPDATE record t
SET term = s.term, discipline_id = s.discipline_id, students = s.students, record_type = s.record_type,
    hours = s.hours, stream = s.stream, classroom_id = s.classroom_id, requirements = s.requirements,
    comment = s.comment, before_week1 = s.before_week1, before_week2 = s.before_week2,
    after_week1 = s.after_week1, after_week2 = s.after_week2, flagged = s.flagged, deleted_at = s.deleted_at
FROM jsonb_to_recordset(@states::jsonb) AS s(id uuid, term term, discipline_id uuid, students int,
         record_type record_type, hours int, stream int, classroom_id uuid,
         requirements classroom_requirement[], comment text, before_week1 int, before_week2 int,
         after_week1 int, after_week2 int, flagged bool, deleted_at timestamptz)
WHERE t.id = s.id;

-- name: GetRecord :one
SELECT * FROM record WHERE id = @id;

-- name: GetRecordsByYear :many
SELECT * FROM record WHERE year_id = @year_id AND (@show_deleted::bool OR deleted_at IS NULL) ORDER BY id;

-- name: GetRecordStates :many
SELECT * FROM record WHERE id = ANY(@ids::uuid[]);

-- name: GetRecordGroups :many
SELECT * FROM record_group WHERE record_id = ANY(@record_ids::uuid[]) ORDER BY record_id, group_id;

-- name: GetRecordTeachers :many
SELECT * FROM record_teacher WHERE record_id = ANY(@record_ids::uuid[]) ORDER BY record_id, teacher_id, is_extra;

-- name: GetUsersWithHours :many
-- назначение считается часами и с нулём часов: оно всё равно привязывает пользователя к записи
SELECT DISTINCT teacher_id FROM record_teacher WHERE teacher_id = ANY(@user_ids::uuid[]) ORDER BY teacher_id;
