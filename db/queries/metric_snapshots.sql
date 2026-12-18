-- name: InsertManualMetricSnapshot :exec
-- One reading of one metric, appended. @value is the number as text (NULL for "not yet available"), already validated by the
-- caller; the table's checks are the second line.
INSERT INTO metric_snapshots (brand_id, intent_id, metric, value, source, measured_at, recorded_at, entered_by)
VALUES (@brand_id, @intent_id, @metric, sqlc.narg('value')::text::numeric, 'manual', @measured_at, @recorded_at, @entered_by);

-- name: LatestMetricSnapshots :many
-- The latest reading of each metric of a Post: the latest measured time wins, and a correction of the same moment (a later row) over
-- the row it corrects. A metric that was never submitted has no row.
SELECT DISTINCT ON (s.metric) s.metric, s.value, s.source, s.measured_at, s.recorded_at, u.email AS entered_by, s.adapter
FROM metric_snapshots s
LEFT JOIN users u ON u.id = s.entered_by
WHERE s.intent_id = @intent_id AND s.brand_id = @brand_id
ORDER BY s.metric, s.measured_at DESC, s.id DESC;
