-- name: CreateRenderJob :one
-- Returns pgx.ErrNoRows when the operation_id already exists.
INSERT INTO render_jobs (operation_id, step, provider, model, status, input, input_checksum,
                         live, estimated_cost_micros, max_cost_micros)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (operation_id) DO NOTHING
RETURNING *;

-- name: GetRenderJob :one
SELECT * FROM render_jobs WHERE id = $1;

-- name: GetRenderJobByOperation :one
SELECT * FROM render_jobs WHERE operation_id = $1;

-- name: ClaimRenderJob :one
-- Only one caller can move a queued job to submitting.
UPDATE render_jobs
SET status = 'submitting', submitted_at = now(), updated_at = now()
WHERE id = $1 AND status = 'queued'
RETURNING *;

-- name: TransitionRenderJob :execrows
UPDATE render_jobs
SET status = @to_status, updated_at = now()
WHERE id = @id AND status = ANY (@from_statuses::text[]);

-- name: MarkRenderJobSubmitted :execrows
UPDATE render_jobs
SET status = 'pending_provider', external_job_id = @external_job_id, updated_at = now()
WHERE id = @id AND status IN ('submitting', 'needs_reconciliation');

-- name: CompleteRenderJob :execrows
-- Terminal states are never left, so a duplicate completion records cost once.
UPDATE render_jobs
SET status = 'succeeded', actual_cost_micros = @actual_cost_micros, cost_source = @cost_source,
    completed_at = now(), updated_at = now()
WHERE id = @id AND status IN ('submitting', 'pending_provider', 'processing', 'needs_reconciliation');

-- name: FailRenderJob :execrows
UPDATE render_jobs
SET status = 'failed', failure_code = @failure_code, failure_message = @failure_message,
    actual_cost_micros = @actual_cost_micros, cost_source = @cost_source,
    completed_at = now(), updated_at = now()
WHERE id = @id AND status IN ('submitting', 'pending_provider', 'processing', 'needs_reconciliation');

-- name: InsertRenderJobAttempt :exec
INSERT INTO render_job_attempts (render_job_id, action, outcome, error, started_at, finished_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertTake :one
INSERT INTO takes (render_job_id, kind, uri, checksum, duration_ms, brand_id, shot_id, size_bytes, poster_uri)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetTake :one
SELECT * FROM takes WHERE id = $1;

-- name: GetTakeByRenderJob :one
SELECT * FROM takes WHERE render_job_id = @render_job_id::bigint;

-- name: InsertTakeQCCheck :one
INSERT INTO take_qc_checks (take_id, aspect, result, reviewer, notes)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: TakeHasQCPass :one
SELECT EXISTS (SELECT 1 FROM take_qc_checks WHERE take_id = $1 AND aspect = $2 AND result = 'PASS');

-- name: ReportRenderJobs :many
SELECT j.operation_id, j.step, j.provider, j.model, j.live, j.status,
       j.estimated_cost_micros, j.actual_cost_micros, j.cost_source, j.failure_code,
       COALESCE((EXTRACT(EPOCH FROM (j.completed_at - j.submitted_at)) * 1000)::bigint, 0)::bigint AS latency_ms,
       (SELECT count(*) FROM render_job_attempts a WHERE a.render_job_id = j.id) AS attempts,
       t.id AS take_id,
       COALESCE((SELECT string_agg(q.aspect || ':' || q.result, ' ' ORDER BY q.aspect)
                 FROM take_qc_checks q WHERE q.take_id = t.id), '')::text AS qc
FROM render_jobs j
LEFT JOIN takes t ON t.render_job_id = j.id
ORDER BY j.id;
