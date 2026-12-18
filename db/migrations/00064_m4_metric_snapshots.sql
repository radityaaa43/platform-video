-- +goose Up
-- M4: Metric Snapshots. A Post is a Publication Intent that is live and has a post ID, so no Post table is added: a snapshot hangs
-- off the intent. One row is one reading of one metric of one Post, appended and never updated or deleted outside an authorized
-- Purge (ADR-0007). A reading that corrects an earlier one is a new row; the latest measured_at (then the latest id) is the reading
-- a page shows.
--
-- value is NULL for "not yet available", which is not a measured 0. A count is a whole number; completion_rate is a percentage with
-- one decimal. The scale of 1 applies to both because the column is shared; the check keeps counts whole.
-- A manual row names the user who entered it; an api row names the adapter that read it (entered_by and adapter are exclusive).
-- Data impact: additive only (a new table); recovery is the Down section.

CREATE TABLE metric_snapshots (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id    bigint NOT NULL,
    intent_id   bigint NOT NULL,
    metric      text NOT NULL CHECK (metric IN ('views', 'likes', 'comments', 'shares', 'saves', 'completion_rate')),
    value       numeric(14, 1),
    source      text NOT NULL CHECK (source IN ('manual', 'api')),
    measured_at timestamptz NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    entered_by  bigint REFERENCES users (id),
    adapter     text CHECK (btrim(adapter) <> ''),
    FOREIGN KEY (intent_id, brand_id) REFERENCES publication_intents (id, brand_id),
    CHECK ((source = 'manual') = (entered_by IS NOT NULL)),
    CHECK ((source = 'api') = (adapter IS NOT NULL)),
    CHECK (
        value IS NULL
        OR (metric = 'completion_rate' AND value BETWEEN 0 AND 100)
        OR (metric <> 'completion_rate' AND value >= 0 AND value = trunc(value))
    )
);
-- The latest reading of a metric of a Post (and, later, within a period) is the first row of this order.
CREATE INDEX metric_snapshots_latest_idx ON metric_snapshots (intent_id, brand_id, metric, measured_at DESC, id DESC);
CREATE INDEX metric_snapshots_entered_by_idx ON metric_snapshots (entered_by) WHERE entered_by IS NOT NULL;

-- +goose Down
DROP TABLE metric_snapshots;
