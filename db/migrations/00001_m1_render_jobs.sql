-- +goose Up
-- M1 Provider validation: Render Job ledger, attempts, Takes and Take QC.
-- Money is stored as integer micro-USD (1 USD = 1,000,000) to avoid floating point.

CREATE TABLE render_jobs (
    id                    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    operation_id          text NOT NULL UNIQUE,
    step                  text NOT NULL CHECK (step IN ('voice', 'talking_video')),
    provider              text NOT NULL,
    model                 text NOT NULL DEFAULT '',
    status                text NOT NULL DEFAULT 'queued' CHECK (status IN (
                              'queued', 'submitting', 'pending_provider', 'processing',
                              'awaiting_budget_override', 'awaiting_limit_override',
                              'needs_reconciliation', 'succeeded', 'failed', 'cancelled')),
    input                 jsonb NOT NULL,
    input_checksum        text NOT NULL,
    live                  boolean NOT NULL,
    currency              text NOT NULL DEFAULT 'USD',
    estimated_cost_micros bigint NOT NULL CHECK (estimated_cost_micros >= 0),
    max_cost_micros       bigint NOT NULL CHECK (max_cost_micros >= 0),
    actual_cost_micros    bigint CHECK (actual_cost_micros >= 0),
    cost_source           text CHECK (cost_source IN ('provider', 'estimate')),
    external_job_id       text,
    failure_code          text,
    failure_message       text,
    created_at            timestamptz NOT NULL DEFAULT now(),
    submitted_at          timestamptz,
    completed_at          timestamptz,
    updated_at            timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX render_jobs_provider_external_job_id_key
    ON render_jobs (provider, external_job_id) WHERE external_job_id IS NOT NULL;

CREATE TABLE render_job_attempts (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    render_job_id bigint NOT NULL REFERENCES render_jobs (id),
    action        text NOT NULL CHECK (action IN ('submit', 'poll', 'reconcile')),
    outcome       text NOT NULL CHECK (outcome IN ('ok', 'ambiguous', 'rejected', 'error')),
    error         text NOT NULL DEFAULT '',
    started_at    timestamptz NOT NULL,
    finished_at   timestamptz NOT NULL
);

CREATE INDEX render_job_attempts_render_job_id_idx ON render_job_attempts (render_job_id);

CREATE TABLE takes (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    render_job_id bigint NOT NULL UNIQUE REFERENCES render_jobs (id),
    kind          text NOT NULL CHECK (kind IN ('audio', 'video')),
    uri           text NOT NULL,
    checksum      text NOT NULL,
    duration_ms   bigint NOT NULL CHECK (duration_ms >= 0),
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE take_qc_checks (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    take_id    bigint NOT NULL REFERENCES takes (id),
    aspect     text NOT NULL CHECK (aspect IN ('pronunciation', 'identity', 'lip_sync', 'artifacts')),
    result     text NOT NULL CHECK (result IN ('PASS', 'FAIL')),
    reviewer   text NOT NULL,
    notes      text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (take_id, aspect)
);

-- +goose Down
DROP TABLE take_qc_checks;
DROP TABLE takes;
DROP TABLE render_job_attempts;
DROP TABLE render_jobs;
