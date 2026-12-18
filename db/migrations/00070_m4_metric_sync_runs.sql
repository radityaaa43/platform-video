-- +goose Up
-- M4: the daily Instagram Insights sync. One row is one sync of one Post on one calendar day (a Jakarta day, the calendar of the
-- Performance Report), unique on that pair: the insert is the claim, so a second worker finds the day taken and does nothing, and a
-- failed day is never retried the same day. 'running' is a claimed day whose answer is not recorded yet; it also stays for a worker
-- that died mid-run, which the next day's run replaces in effect (the Meta call is never repeated for the same day).
-- error holds no token: the application redacts it before it is stored. A sync writes only api rows of metric_snapshots, never
-- completion_rate, so a manually entered completion rate stays the latest reading.
-- Data impact: additive only (a new table); recovery is the Down section.

CREATE TABLE metric_sync_runs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id    bigint NOT NULL,
    intent_id   bigint NOT NULL,
    run_date    date NOT NULL,
    status      text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'succeeded', 'failed')),
    error       text,
    started_at  timestamptz NOT NULL,
    finished_at timestamptz,
    FOREIGN KEY (intent_id, brand_id) REFERENCES publication_intents (id, brand_id),
    UNIQUE (intent_id, run_date),
    CHECK ((status = 'running') = (finished_at IS NULL)),
    CHECK ((status = 'failed') = (error IS NOT NULL))
);
-- The report reads the last successful sync of each Post of a Brand.
CREATE INDEX metric_sync_runs_succeeded_idx ON metric_sync_runs (brand_id, intent_id, finished_at DESC) WHERE status = 'succeeded';

-- +goose Down
DROP TABLE metric_sync_runs;
