-- +goose NO TRANSACTION

-- +goose Up

CREATE INDEX CONCURRENTLY stale_trips_coalesce_idx
    ON trips ((COALESCE(last_position_at, started_at)))
    WHERE status = 'active';

DROP INDEX CONCURRENTLY IF EXISTS stale_trips_idx;

-- +goose Down

CREATE INDEX CONCURRENTLY stale_trips_idx ON trips (status, last_position_at)
WHERE status = 'active';

DROP INDEX CONCURRENTLY IF EXISTS stale_trips_coalesce_idx;