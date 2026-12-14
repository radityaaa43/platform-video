-- name: GetBrandOverviewCounts :one
-- What the Brand overview counts. A Take waits for QC while it is a video Take with no review, as in the QC queue.
SELECT (SELECT count(*) FROM campaigns WHERE brand_id = @brand_id::bigint)::int AS campaigns,
       (SELECT count(*) FROM skus WHERE brand_id = @brand_id::bigint)::int AS skus,
       (SELECT count(*) FROM takes t WHERE t.brand_id = @brand_id::bigint AND t.kind = 'video'
          AND NOT EXISTS (SELECT 1 FROM take_reviews r WHERE r.take_id = t.id))::int AS takes_waiting_for_qc;

-- name: ListBrandRunningVariants :many
-- The Brand's Variants whose latest Storyboard Version has no Video Version yet, newest first: a draft, or locked and in
-- production. variants_in_production counts the locked ones across all rows, past the limit.
-- shortcut: the first 20 only and no paging; page it when a Brand runs more Variants than an overview can list.
WITH latest AS (
    SELECT DISTINCT ON (sv.variant_id) sv.id, sv.variant_id, sv.locked_at
    FROM storyboard_versions sv
    WHERE sv.brand_id = @brand_id::bigint
    ORDER BY sv.variant_id, sv.version DESC
)
SELECT v.id, v.position, v.ad_id, a.campaign_id, c.name AS campaign_name, a.core_message, l.id AS storyboard_version_id,
       (l.locked_at IS NOT NULL)::boolean AS locked,
       (count(*) FILTER (WHERE l.locked_at IS NOT NULL) OVER ())::int AS variants_in_production
FROM latest l
JOIN variants v ON v.id = l.variant_id AND v.brand_id = @brand_id::bigint
JOIN ads a ON a.id = v.ad_id AND a.brand_id = v.brand_id
JOIN campaigns c ON c.id = a.campaign_id AND c.brand_id = a.brand_id
WHERE NOT EXISTS (SELECT 1 FROM video_versions vv WHERE vv.storyboard_version_id = l.id)
ORDER BY v.id DESC
LIMIT 20;
