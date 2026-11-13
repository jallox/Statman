-- Optional, manual migration. Not executed by `goose up` because it lives in a subdirectory.
-- Requires the TimescaleDB extension to be installed in the target database.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS timescaledb;
SELECT create_hypertable('check_results', 'checked_at', if_not_exists => TRUE,
                         migrate_data => TRUE);

-- +goose Down
SELECT drop_hypertable('check_results', if_exists => TRUE);
DROP EXTENSION IF EXISTS timescaledb;
