-- Учебные годы, models.Year

-- +goose Up

CREATE TABLE years (
    id                     uuid        PRIMARY KEY,
    name                   integer     NOT NULL CHECK (name >= 0), -- год начала (2023), не уникален
    wage_normal_hours      integer     NOT NULL CHECK (wage_normal_hours >= 0),
    ext_hourly_wage_tier1  integer     NOT NULL CHECK (ext_hourly_wage_tier1 >= 0),
    ext_hourly_wage_tier2  integer     NOT NULL CHECK (ext_hourly_wage_tier2 >= 0),
    ext_hourly_wage_tier3  integer     NOT NULL CHECK (ext_hourly_wage_tier3 >= 0),
    wage_tolerance         integer     NOT NULL CHECK (wage_tolerance >= 0),
    deleted_at             timestamptz NULL
);

-- +goose StatementBegin
-- year_state состояние года в форме YearData; NULL, если года нет
CREATE FUNCTION year_state(id uuid) RETURNS jsonb
    LANGUAGE sql STABLE AS
$$
SELECT jsonb_build_object(
    'name', y.name,
    'wage_normal_hours', y.wage_normal_hours,
    'ext_hourly_wage_tier1', y.ext_hourly_wage_tier1,
    'ext_hourly_wage_tier2', y.ext_hourly_wage_tier2,
    'ext_hourly_wage_tier3', y.ext_hourly_wage_tier3,
    'wage_tolerance', y.wage_tolerance,
    'deleted_at', y.deleted_at
)
FROM years y
WHERE y.id = year_state.id
$$;
-- +goose StatementEnd

CREATE TABLE year_logs (
    log_set_id uuid  NOT NULL REFERENCES log_sets (id) ON DELETE CASCADE,
    entity_id  uuid  NOT NULL REFERENCES years (id) DEFERRABLE INITIALLY DEFERRED,
    prev       jsonb NULL, -- NULL - год создан в этом LogSet
    new        jsonb NOT NULL,
    PRIMARY KEY (log_set_id, entity_id)
);

CREATE INDEX year_logs_entity_id_log_set_id_idx ON year_logs (entity_id, log_set_id);

CREATE TRIGGER log_before BEFORE INSERT OR UPDATE OR DELETE ON years
    FOR EACH ROW EXECUTE FUNCTION log_before('year_logs', 'year_state', 'id');
CREATE TRIGGER log_after AFTER INSERT OR UPDATE OR DELETE ON years
    FOR EACH ROW EXECUTE FUNCTION log_after('year_logs', 'year_state', 'id');

-- LogSet создания года ссылается на сам год, который вставляется позже
ALTER TABLE log_sets
    ADD CONSTRAINT log_sets_year_id_fkey FOREIGN KEY (year_id) REFERENCES years (id) DEFERRABLE INITIALLY DEFERRED;

-- +goose Down

ALTER TABLE log_sets DROP CONSTRAINT log_sets_year_id_fkey;
DROP TABLE year_logs;
DROP TABLE years;
DROP FUNCTION year_state(uuid);
