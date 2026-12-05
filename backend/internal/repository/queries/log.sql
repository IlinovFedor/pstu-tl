-- name: InsertLogSet :exec
INSERT INTO log_set (id, actor_id, kind, year_id, reverts_log_set_id)
VALUES (@id, @actor_id, @kind, @year_id, @reverts_log_set_id);

-- name: GetLogSet :one
SELECT * FROM log_set WHERE id = @id;

-- name: GetLogSetsByYear :many
-- лента операций года (NULL - справочники) от новых к старым; changes_count - число изменённых сущностей
SELECT sqlc.embed(s),
       (SELECT count(DISTINCT (l.domain, l.entity_id)) FROM log l WHERE l.log_set_id = s.id)::int AS changes_count
FROM log_set s
WHERE s.year_id IS NOT DISTINCT FROM sqlc.narg(year_id)::uuid
ORDER BY s.id DESC;

-- name: GetLogsByLogSet :many
SELECT * FROM log WHERE log_set_id = @log_set_id AND domain = @domain ORDER BY id;

-- name: GetEntityLogs :many
SELECT sqlc.embed(s), sqlc.embed(l)
FROM log l
JOIN log_set s ON s.id = l.log_set_id
WHERE l.entity_id = @entity_id AND l.domain = @domain
ORDER BY l.log_set_id, l.id;

-- name: LogSetHasLogs :one
-- WithLogSet в конце операции: логи LogSet пишут триггеры сразу, снимки - при закрытии, поэтому до закрытия
-- уже видно, изменил ли он что-нибудь
SELECT EXISTS (SELECT FROM log WHERE log_set_id = @log_set_id);
