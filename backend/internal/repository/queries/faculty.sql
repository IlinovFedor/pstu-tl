-- name: InsertFaculty :exec
INSERT INTO faculty (id, name, deleted_at) VALUES (@id, @name, @deleted_at);

-- name: GetFaculty :one
SELECT * FROM faculty WHERE id = @id;

-- name: GetFaculties :many
SELECT * FROM faculty WHERE @show_deleted::bool OR deleted_at IS NULL ORDER BY id;

-- name: GetFacultyStates :many
SELECT * FROM faculty WHERE id = ANY(@ids::uuid[]);

-- name: SetFacultyStates :exec
-- states - jsonb-массив строк faculty
UPDATE faculty t SET name = s.name, deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::faculty, @states::jsonb) s
WHERE t.id = s.id;

-- name: UpsertFaculties :many
-- ADR 0002: варианты одного имени склеиваются (первое написание), живые не меняются, удалённые
-- восстанавливаются. ON CONFLICT нельзя: BEFORE INSERT триггер лога сработал бы и на найденные строки
WITH input AS (
    SELECT unnest(@ids::uuid[]) AS id, unnest(@names::text[]) COLLATE ci AS name,
           generate_subscripts(@ids::uuid[], 1) AS ord
), fresh AS (
    SELECT DISTINCT ON (name) id, name FROM input ORDER BY name, ord
), ins AS (
    INSERT INTO faculty (id, name)
    SELECT f.id, f.name FROM fresh f
    WHERE NOT EXISTS (SELECT FROM faculty t WHERE t.name = f.name)
    RETURNING id, name, deleted_at
), res AS (
    UPDATE faculty t SET deleted_at = NULL
    FROM fresh f
    WHERE t.name = f.name AND t.deleted_at IS NOT NULL
    RETURNING t.id, t.name, t.deleted_at
), found AS (
    SELECT t.id, t.name, t.deleted_at FROM faculty t
    WHERE t.deleted_at IS NULL AND EXISTS (SELECT FROM fresh f WHERE f.name = t.name)
)
SELECT x.id, x.name, x.deleted_at
FROM input i
JOIN (SELECT * FROM ins UNION ALL SELECT * FROM res UNION ALL SELECT * FROM found) x ON x.name = i.name
ORDER BY i.ord;
