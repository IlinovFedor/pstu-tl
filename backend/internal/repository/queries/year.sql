-- name: InsertYear :exec
INSERT INTO year (id, name, wage_normal_hours, ext_hourly_wage_tier1, ext_hourly_wage_tier2, ext_hourly_wage_tier3,
                  wage_tolerance, deleted_at)
VALUES (@id, @name, @wage_normal_hours, @ext_hourly_wage_tier1, @ext_hourly_wage_tier2, @ext_hourly_wage_tier3,
        @wage_tolerance, @deleted_at);

-- name: GetYear :one
SELECT * FROM year WHERE id = @id;

-- name: YearExists :one
SELECT EXISTS (SELECT 1 FROM year WHERE id = @id);

-- name: GetYears :many
SELECT * FROM year WHERE @show_deleted::bool OR deleted_at IS NULL ORDER BY id;

-- name: GetYearStates :many
SELECT * FROM year WHERE id = ANY(@ids::uuid[]);

-- name: SetYearStates :exec
-- states - jsonb-массив строк year
UPDATE year t
SET name                  = s.name,
    wage_normal_hours     = s.wage_normal_hours,
    ext_hourly_wage_tier1 = s.ext_hourly_wage_tier1,
    ext_hourly_wage_tier2 = s.ext_hourly_wage_tier2,
    ext_hourly_wage_tier3 = s.ext_hourly_wage_tier3,
    wage_tolerance        = s.wage_tolerance,
    deleted_at            = s.deleted_at
FROM jsonb_populate_recordset(NULL::year, @states::jsonb) s
WHERE t.id = s.id;
