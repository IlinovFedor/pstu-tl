-- Учебный год. name - год начала, не уникален: годы различаются по id

-- +goose Up
ALTER TYPE log_domain ADD VALUE 'year';

CREATE TABLE year (
    id                    uuid PRIMARY KEY,
    name                  int NOT NULL,
    wage_normal_hours     int NOT NULL,
    ext_hourly_wage_tier1 int NOT NULL,
    ext_hourly_wage_tier2 int NOT NULL,
    ext_hourly_wage_tier3 int NOT NULL,
    wage_tolerance        int NOT NULL,
    deleted_at            timestamptz
);

ALTER TABLE log_set ADD FOREIGN KEY (year_id) REFERENCES year (id);

GRANT SELECT, INSERT ON year TO service;
GRANT UPDATE (name, wage_normal_hours, ext_hourly_wage_tier1, ext_hourly_wage_tier2, ext_hourly_wage_tier3,
              wage_tolerance, deleted_at) ON year TO service;

CREATE FUNCTION snapshots_year(ids uuid[]) RETURNS TABLE (id uuid, snap jsonb)
    LANGUAGE sql STABLE AS 'SELECT t.id, to_jsonb(t) FROM year t WHERE t.id = ANY(ids)';

SELECT attach_log('year', 'year', 'id');

-- +goose Down
-- значение log_domain удалить нельзя, остаётся
DELETE FROM log WHERE domain = 'year';
ALTER TABLE log_set DROP CONSTRAINT log_set_year_id_fkey;
DROP TABLE year;
DROP FUNCTION snapshots_year(uuid[]);
DROP FUNCTION log_capture_year();
