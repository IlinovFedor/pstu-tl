-- name: InsertDepartment :exec
INSERT INTO department (id, name, deleted_at) VALUES (@id, @name, @deleted_at);

-- name: GetDepartment :one
SELECT * FROM department WHERE id = @id;

-- name: GetDepartments :many
SELECT * FROM department WHERE @show_deleted::bool OR deleted_at IS NULL ORDER BY id;

-- name: GetDepartmentStates :many
SELECT * FROM department WHERE id = ANY(@ids::uuid[]);

-- name: SetDepartmentStates :exec
-- states - jsonb-массив строк department
UPDATE department t SET name = s.name, deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::department, @states::jsonb) s
WHERE t.id = s.id;

-- name: UpsertDepartments :many
-- ADR 0002: варианты одного имени склеиваются (первое написание), живые не меняются, удалённые
-- восстанавливаются. ON CONFLICT нельзя: BEFORE INSERT триггер лога сработал бы и на найденные строки
WITH input AS (
    SELECT unnest(@ids::uuid[]) AS id, unnest(@names::text[]) COLLATE ci AS name,
           generate_subscripts(@ids::uuid[], 1) AS ord
), fresh AS (
    SELECT DISTINCT ON (name) id, name FROM input ORDER BY name, ord
), ins AS (
    INSERT INTO department (id, name)
    SELECT f.id, f.name FROM fresh f
    WHERE NOT EXISTS (SELECT FROM department t WHERE t.name = f.name)
    RETURNING id, name, deleted_at
), res AS (
    UPDATE department t SET deleted_at = NULL
    FROM fresh f
    WHERE t.name = f.name AND t.deleted_at IS NOT NULL
    RETURNING t.id, t.name, t.deleted_at
), found AS (
    SELECT t.id, t.name, t.deleted_at FROM department t
    WHERE t.deleted_at IS NULL AND EXISTS (SELECT FROM fresh f WHERE f.name = t.name)
)
SELECT x.id, x.name, x.deleted_at
FROM input i
JOIN (SELECT * FROM ins UNION ALL SELECT * FROM res UNION ALL SELECT * FROM found) x ON x.name = i.name
ORDER BY i.ord;
