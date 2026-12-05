-- name: InsertFileImport :exec
INSERT INTO file_import (id, year_id, name, hash, teacher_hours, deleted_at)
VALUES (@id, @year_id, @name, @hash, @teacher_hours, @deleted_at);

-- name: GetFileImport :one
SELECT * FROM file_import WHERE id = @id;

-- name: GetLiveFileImport :one
SELECT * FROM file_import WHERE year_id = @year_id AND deleted_at IS NULL;

-- name: GetFileImportsByYear :many
SELECT * FROM file_import WHERE year_id = @year_id AND (@show_deleted::bool OR deleted_at IS NULL) ORDER BY id;

-- name: GetFileImportIDs :many
SELECT id FROM file_import ORDER BY id;

-- name: GetFileImportStates :many
SELECT * FROM file_import WHERE id = ANY(@ids::uuid[]);

-- name: SetFileImportStates :exec
-- states - jsonb-массив строк file_import; сервис может менять только deleted_at
UPDATE file_import t SET deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::file_import, @states::jsonb) s
WHERE t.id = s.id;
