-- name: InsertYearTeachers :exec
-- teachers - jsonb-массив строк year_teacher (ставка бывает NULL, поэтому не unnest)
INSERT INTO year_teacher (id, year_id, user_id, job, wage, deleted_at)
SELECT p.id, p.year_id, p.user_id, p.job, p.wage, p.deleted_at
FROM jsonb_to_recordset(@teachers::jsonb) AS p(id uuid, year_id uuid, user_id uuid, job job, wage real,
                                               deleted_at timestamptz);

-- name: GetYearTeacher :one
SELECT * FROM year_teacher WHERE year_id = @year_id AND user_id = @user_id;

-- name: GetYearTeachers :many
SELECT * FROM year_teacher WHERE year_id = @year_id ORDER BY id;

-- name: GetLatestYearTeachers :many
-- последняя строка каждого пользователя в годах, кроме except_year_id: по году начала, затем по id;
-- удалённые строки и строки удалённых годов тоже
SELECT DISTINCT ON (t.user_id) t.id, t.year_id, t.user_id, t.job, t.wage, t.deleted_at
FROM year_teacher t
JOIN year y ON y.id = t.year_id
WHERE t.user_id = ANY(@user_ids::uuid[]) AND t.year_id <> @except_year_id
ORDER BY t.user_id, y.name DESC, t.id DESC;

-- name: GetYearTeacherIDs :many
-- строки состава (удалённые тоже) по парам (год, пользователь); массивы одной длины
SELECT t.id, t.year_id, t.user_id FROM year_teacher t
WHERE (t.year_id, t.user_id) IN (SELECT unnest(@year_ids::uuid[]), unnest(@user_ids::uuid[]));

-- name: GetYearTeacherStates :many
SELECT * FROM year_teacher WHERE id = ANY(@ids::uuid[]);

-- name: SetYearTeacherStates :exec
-- states - jsonb-массив строк year_teacher; год и пользователь не меняются
UPDATE year_teacher t SET job = s.job, wage = s.wage, deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::year_teacher, @states::jsonb) s
WHERE t.id = s.id;
