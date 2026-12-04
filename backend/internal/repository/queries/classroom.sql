-- name: InsertClassroom :exec
INSERT INTO classroom (id, building_id, name, deleted_at) VALUES (@id, @building_id, @name, @deleted_at);

-- name: GetClassroom :one
SELECT * FROM classroom WHERE id = @id;

-- name: GetClassrooms :many
SELECT * FROM classroom WHERE @show_deleted::bool OR deleted_at IS NULL ORDER BY id;

-- name: GetClassroomStates :many
SELECT * FROM classroom WHERE id = ANY(@ids::uuid[]);

-- name: SetClassroomStates :exec
-- states - jsonb-массив строк classroom
UPDATE classroom t SET building_id = s.building_id, name = s.name, deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::classroom, @states::jsonb) s
WHERE t.id = s.id;

-- name: UpsertClassrooms :many
-- Ключ (корпус, имя без регистра), семантика как у UpsertFaculties (ADR 0002). ON CONFLICT нельзя: триггер лога
WITH input AS (
    SELECT unnest(@ids::uuid[]) AS id, unnest(@building_ids::uuid[]) AS building_id,
           unnest(@names::text[]) COLLATE ci AS name, generate_subscripts(@ids::uuid[], 1) AS ord
), fresh AS (
    SELECT DISTINCT ON (building_id, name) id, building_id, name FROM input ORDER BY building_id, name, ord
), ins AS (
    INSERT INTO classroom (id, building_id, name)
    SELECT f.id, f.building_id, f.name FROM fresh f
    WHERE NOT EXISTS (SELECT FROM classroom t WHERE t.building_id = f.building_id AND t.name = f.name)
    RETURNING id, building_id, name, deleted_at
), res AS (
    UPDATE classroom t SET deleted_at = NULL
    FROM fresh f
    WHERE t.building_id = f.building_id AND t.name = f.name AND t.deleted_at IS NOT NULL
    RETURNING t.id, t.building_id, t.name, t.deleted_at
), found AS (
    SELECT t.id, t.building_id, t.name, t.deleted_at FROM classroom t
    WHERE t.deleted_at IS NULL
      AND EXISTS (SELECT FROM fresh f WHERE f.building_id = t.building_id AND f.name = t.name)
)
SELECT x.id, x.building_id, x.name, x.deleted_at
FROM input i
JOIN (SELECT * FROM ins UNION ALL SELECT * FROM res UNION ALL SELECT * FROM found) x
    ON x.building_id = i.building_id AND x.name = i.name
ORDER BY i.ord;
