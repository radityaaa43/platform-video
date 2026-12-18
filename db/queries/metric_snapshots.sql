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

-- name: ListReportPosts :many
-- The Posts of a Brand a Performance Report lists for [@period_start, @period_end): published before the period ends, and either
-- published inside it or holding a reading measured inside it. By Variant, then channel, then publication time.
-- shortcut: no paging; a Brand's Posts are in the hundreds. Page it when a Brand outgrows that.
SELECT i.id, a.channel, a.handle, i.external_post_id, i.published_at,
       var.id AS variant_id, var.position AS variant_position, ad.id AS ad_id, ad.core_message, ca.id AS campaign_id, ca.name AS campaign_name
FROM publication_intents i
JOIN publication_packages p ON p.id = i.package_id AND p.brand_id = i.brand_id
JOIN brand_accounts a ON a.id = i.account_id AND a.brand_id = i.brand_id
JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id AND sv.brand_id = vv.brand_id
JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id
JOIN campaigns ca ON ca.id = ad.campaign_id AND ca.brand_id = ad.brand_id
WHERE i.brand_id = @brand_id AND i.status = 'published' AND i.published_at < @period_end
  AND (i.published_at >= @period_start OR EXISTS (
      SELECT 1 FROM metric_snapshots s
      WHERE s.intent_id = i.id AND s.brand_id = i.brand_id AND s.measured_at >= @period_start AND s.measured_at < @period_end))
ORDER BY var.id, a.channel, i.published_at, i.id;

-- name: ListReportReadings :many
-- The latest reading of each metric of each Post of a Brand measured inside [@period_start, @period_end): the latest measured time
-- wins, then the later row. A reading outside the period never wins. It names no person.
SELECT DISTINCT ON (s.intent_id, s.metric) s.intent_id, s.metric, s.value, s.source, s.measured_at
FROM metric_snapshots s
WHERE s.brand_id = @brand_id AND s.measured_at >= @period_start AND s.measured_at < @period_end
ORDER BY s.intent_id, s.metric, s.measured_at DESC, s.id DESC;
