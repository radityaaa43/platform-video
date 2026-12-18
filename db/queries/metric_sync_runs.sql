-- name: ListInsightPosts :many
-- The Instagram Posts of every Brand to sync on a day: published (live, with the channel post ID) after a cutoff, on a connected
-- account, and with no sync run yet that day, whatever its outcome. TikTok Posts are manual only and never listed.
SELECT i.id, i.brand_id
FROM publication_intents i
JOIN brand_accounts a ON a.id = i.account_id AND a.brand_id = i.brand_id
WHERE i.status = 'published' AND i.external_post_id IS NOT NULL AND i.published_at > @cutoff::timestamptz
  AND a.channel = 'instagram' AND a.mode = 'api'
  AND NOT EXISTS (SELECT 1 FROM metric_sync_runs r WHERE r.intent_id = i.id AND r.brand_id = i.brand_id AND r.run_date = @run_date::date)
ORDER BY i.id;

-- name: ClaimMetricSyncRun :one
-- The claim of a Post's day: no row comes back when the day is taken, which a second worker takes as "nothing to do".
INSERT INTO metric_sync_runs (brand_id, intent_id, run_date, started_at)
VALUES (@brand_id, @intent_id, @run_date, @started_at)
ON CONFLICT (intent_id, run_date) DO NOTHING
RETURNING id;

-- name: FinishMetricSyncRun :exec
UPDATE metric_sync_runs SET status = @status, error = sqlc.narg('error'), finished_at = @finished_at WHERE id = @id;

-- name: InsertApiMetricSnapshot :exec
-- One reading of one metric read by an adapter, appended; the table's checks keep a count whole and non-negative.
INSERT INTO metric_snapshots (brand_id, intent_id, metric, value, source, measured_at, recorded_at, adapter)
VALUES (@brand_id, @intent_id, @metric, sqlc.arg('value')::text::numeric, 'api', @measured_at, @measured_at, @adapter);

-- name: ListReportSyncs :many
-- When each Post of a Brand was last synced successfully; a Post never synced has no row.
SELECT intent_id, max(finished_at)::timestamptz AS last_synced_at
FROM metric_sync_runs
WHERE brand_id = @brand_id AND status = 'succeeded'
GROUP BY intent_id;
