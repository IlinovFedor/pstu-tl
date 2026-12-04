-- name: InsertRecords :copyfrom
INSERT INTO record (id, year_id, term, discipline_id, students, record_type, hours, stream, classroom_id,
                    requirements, comment, before_week1, before_week2, after_week1, after_week2, flagged, deleted_at)
VALUES (@id, @year_id, @term, @discipline_id, @students, @record_type, @hours, @stream, @classroom_id,
        @requirements, @comment, @before_week1, @before_week2, @after_week1, @after_week2, @flagged, @deleted_at);

-- name: InsertRecordGroups :copyfrom
INSERT INTO record_group (record_id, group_id, subgroup) VALUES (@record_id, @group_id, @subgroup);

-- name: InsertRecordTeachers :copyfrom
INSERT INTO record_teacher (record_id, teacher_id, is_extra, hours) VALUES (@record_id, @teacher_id, @is_extra, @hours);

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
