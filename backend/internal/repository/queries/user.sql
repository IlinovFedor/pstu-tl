-- name: InsertUser :exec
INSERT INTO users (id, login, name, role, department_id, wage, password_hash, deleted_at)
VALUES (@id, @login, @name, @role, @department_id, @wage, @password_hash, @deleted_at);

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: GetUserByLogin :one
-- login COLLATE ci: сравнение без учёта регистра
SELECT * FROM users WHERE login = @login;

-- name: GetUsers :many
-- teacher_roles - роли-должности (models.UserRole.IsTeacher); has_password NULL - все. Массивы enum идут
-- как text[]: pgx не знает OID user_role[]
SELECT * FROM users
WHERE (@show_deleted::bool OR deleted_at IS NULL)
  AND (NOT @teachers_only::bool OR role::text = ANY(@teacher_roles::text[]))
  AND (sqlc.narg(has_password)::bool IS NULL OR (password_hash IS NOT NULL) = sqlc.narg(has_password)::bool)
ORDER BY id;

-- name: GetUsersByIDs :many
SELECT * FROM users WHERE id = ANY(@ids::uuid[]) ORDER BY id;

-- name: GetTeachersByYear :many
-- живые преподаватели и удалённые с назначением в живой записи года; часы назначения не проверяются
SELECT * FROM users u
WHERE u.role::text = ANY(@teacher_roles::text[])
  AND (u.deleted_at IS NULL OR EXISTS (
    SELECT FROM record_teacher rt
    JOIN record r ON r.id = rt.record_id
    WHERE rt.teacher_id = u.id AND r.year_id = @year_id AND r.deleted_at IS NULL))
ORDER BY u.id;

-- name: GetTakenLogins :many
-- base и base с числом на конце без учёта регистра. Регулярки и LIKE на коллации ci не работают, поэтому
-- сравнение на lower(login COLLATE "default"), а хвост после base проверяется отдельно: экранировать base не нужно
SELECT lower(login COLLATE "default")::text AS login
FROM users
WHERE starts_with(lower(login COLLATE "default"), lower(@base::text))
  AND substr(lower(login COLLATE "default"), length(@base::text) + 1) ~ '^[0-9]*$'
ORDER BY 1;

-- name: GetUserStates :many
SELECT * FROM users WHERE id = ANY(@ids::uuid[]);

-- name: SetUserStates :exec
-- states - jsonb-массив строк users; password_hash не трогается: в UserData его нет
UPDATE users t
SET login         = s.login,
    name          = s.name,
    role          = s.role,
    department_id = s.department_id,
    wage          = s.wage,
    deleted_at    = s.deleted_at
FROM jsonb_populate_recordset(NULL::users, @states::jsonb) s
WHERE t.id = s.id;

-- name: SetPasswordHashes :execrows
-- пустой хеш - пароля нет (NULL). Триггер пишет лог без видимых изменений: хеша в снимке нет
UPDATE users t SET password_hash = nullif(s.hash, '')
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@hashes::text[]) AS hash) s
WHERE t.id = s.id;

-- name: UpsertTeachers :many
-- ADR 0002/0003: ключ (кафедра, имя), варианты ключа склеиваются (первое написание), живые не меняются,
-- удалённые восстанавливаются. ON CONFLICT нельзя: BEFORE INSERT триггер лога сработал бы и на найденные строки.
-- roles и wages - text[]: pgx не знает OID массивов enum
WITH input AS (
    SELECT unnest(@ids::uuid[]) AS id, unnest(@logins::text[]) AS login, unnest(@names::text[]) COLLATE ci AS name,
           unnest(@roles::text[])::user_role AS role, unnest(@department_ids::uuid[]) AS department_id,
           unnest(@wages::text[])::teacher_wage AS wage, generate_subscripts(@ids::uuid[], 1) AS ord
), fresh AS (
    SELECT DISTINCT ON (department_id, name) id, login, name, role, department_id, wage
    FROM input ORDER BY department_id, name, ord
), ins AS (
    INSERT INTO users (id, login, name, role, department_id, wage)
    SELECT f.id, f.login, f.name, f.role, f.department_id, f.wage FROM fresh f
    WHERE NOT EXISTS (SELECT FROM users t WHERE t.department_id = f.department_id AND t.name = f.name)
    RETURNING id, login, name, role, department_id, wage, password_hash, deleted_at
), res AS (
    UPDATE users t SET deleted_at = NULL
    FROM fresh f
    WHERE t.department_id = f.department_id AND t.name = f.name AND t.deleted_at IS NOT NULL
    RETURNING t.id, t.login, t.name, t.role, t.department_id, t.wage, t.password_hash, t.deleted_at
), found AS (
    SELECT t.id, t.login, t.name, t.role, t.department_id, t.wage, t.password_hash, t.deleted_at FROM users t
    WHERE t.deleted_at IS NULL
      AND EXISTS (SELECT FROM fresh f WHERE f.department_id = t.department_id AND f.name = t.name)
)
SELECT x.id, x.login, x.name, x.role, x.department_id, x.wage, x.password_hash, x.deleted_at
FROM input i
JOIN (SELECT * FROM ins UNION ALL SELECT * FROM res UNION ALL SELECT * FROM found) x
  ON x.department_id = i.department_id AND x.name = i.name
ORDER BY i.ord;
