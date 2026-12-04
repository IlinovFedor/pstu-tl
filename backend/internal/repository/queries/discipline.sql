-- name: InsertDiscipline :exec
INSERT INTO discipline (id, name, deleted_at) VALUES (@id, @name, @deleted_at);

-- name: GetDiscipline :one
SELECT * FROM discipline WHERE id = @id;

-- name: GetDisciplines :many
SELECT * FROM discipline WHERE @show_deleted::bool OR deleted_at IS NULL ORDER BY id;

-- name: GetDisciplineStates :many
SELECT * FROM discipline WHERE id = ANY(@ids::uuid[]);

-- name: SetDisciplineStates :exec
-- states - jsonb-массив строк discipline
UPDATE discipline t SET name = s.name, deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::discipline, @states::jsonb) s
WHERE t.id = s.id;

-- name: UpsertDisciplines :many
-- ADR 0002: варианты одного имени склеиваются (первое написание), живые не меняются, удалённые
-- восстанавливаются. ON CONFLICT нельзя: BEFORE INSERT триггер лога сработал бы и на найденные строки
WITH input AS (
    SELECT unnest(@ids::uuid[]) AS id, unnest(@names::text[]) COLLATE ci AS name,
           generate_subscripts(@ids::uuid[], 1) AS ord
), fresh AS (
    SELECT DISTINCT ON (name) id, name FROM input ORDER BY name, ord
), ins AS (
    INSERT INTO discipline (id, name)
    SELECT f.id, f.name FROM fresh f
    WHERE NOT EXISTS (SELECT FROM discipline t WHERE t.name = f.name)
    RETURNING id, name, deleted_at
), res AS (
    UPDATE discipline t SET deleted_at = NULL
    FROM fresh f
    WHERE t.name = f.name AND t.deleted_at IS NOT NULL
    RETURNING t.id, t.name, t.deleted_at
), found AS (
    SELECT t.id, t.name, t.deleted_at FROM discipline t
    WHERE t.deleted_at IS NULL AND EXISTS (SELECT FROM fresh f WHERE f.name = t.name)
)
SELECT x.id, x.name, x.deleted_at
FROM input i
JOIN (SELECT * FROM ins UNION ALL SELECT * FROM res UNION ALL SELECT * FROM found) x ON x.name = i.name
ORDER BY i.ord;

-- name: GetDisciplinesByIDs :many
SELECT * FROM discipline WHERE id = ANY(@ids::uuid[]) AND (@show_deleted::bool OR deleted_at IS NULL) ORDER BY id;

-- name: GetDisciplinesByYear :many
-- дисциплины живых записей года, включая удалённые дисциплины
SELECT * FROM discipline d
WHERE EXISTS (SELECT FROM record r WHERE r.discipline_id = d.id AND r.year_id = @year_id AND r.deleted_at IS NULL)
ORDER BY d.id;
