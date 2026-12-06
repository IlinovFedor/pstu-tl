-- name: InsertUser :exec
INSERT INTO users (id, login, name, role, password_hash, deleted_at)
VALUES (@id, @login, @name, @role, @password_hash, @deleted_at);

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: GetUserByLogin :one
-- login COLLATE ci: сравнение без учёта регистра
SELECT * FROM users WHERE login = @login;

-- name: GetUsers :many
-- has_password NULL - все
SELECT * FROM users
WHERE (@show_deleted::bool OR deleted_at IS NULL)
  AND (sqlc.narg(has_password)::bool IS NULL OR (password_hash IS NOT NULL) = sqlc.narg(has_password)::bool)
ORDER BY id;

-- name: GetUsersByIDs :many
SELECT * FROM users WHERE id = ANY(@ids::uuid[]) ORDER BY id;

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
-- states - jsonb-массив строк users; роль не меняется, password_hash не трогается: в UserData его нет
UPDATE users t
SET login      = s.login,
    name       = s.name,
    deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::users, @states::jsonb) s
WHERE t.id = s.id;

-- name: SetPasswordHashes :execrows
-- пустой хеш - пароля нет (NULL). Триггер пишет лог без видимых изменений: хеша в снимке нет
UPDATE users t SET password_hash = nullif(s.hash, '')
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@hashes::text[]) AS hash) s
WHERE t.id = s.id;

-- name: UpsertUsersByName :many
-- Ключ - имя без учёта регистра, варианты имени склеиваются (первое написание). Отсутствующие создаются
-- с ролью user и без пароля, найденные (удалённые тоже) не меняются
WITH input AS (
    SELECT unnest(@ids::uuid[]) AS id, unnest(@logins::text[]) AS login, unnest(@names::text[]) COLLATE ci AS name,
           generate_subscripts(@ids::uuid[], 1) AS ord
), fresh AS (
    SELECT DISTINCT ON (name) id, login, name FROM input ORDER BY name, ord
), ins AS (
    INSERT INTO users (id, login, name, role)
    SELECT f.id, f.login, f.name, 'user' FROM fresh f
    WHERE NOT EXISTS (SELECT FROM users t WHERE t.name = f.name)
    RETURNING id, login, name, role, password_hash, deleted_at
), found AS (
    SELECT t.id, t.login, t.name, t.role, t.password_hash, t.deleted_at FROM users t
    WHERE EXISTS (SELECT FROM fresh f WHERE f.name = t.name)
)
SELECT x.id, x.login, x.name, x.role, x.password_hash, x.deleted_at
FROM input i
JOIN (SELECT * FROM ins UNION ALL SELECT * FROM found) x ON x.name = i.name
ORDER BY i.ord;
