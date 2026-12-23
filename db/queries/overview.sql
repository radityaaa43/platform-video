-- name: GetBrandOverviewCounts :one
-- What the Brand overview counts. A Take waits for QC while it is a video Take or keyframe still with no review, as in the QC queue.
-- The has_ columns are the setup steps: a Voice Version with its vendor voice, the two Scenes the Character gate tests,
-- a SKU's reference photo, an Approved Claim whose newest version has not expired, and a recorded account.
SELECT (SELECT count(*) FROM campaigns WHERE brand_id = @brand_id::bigint)::int AS campaigns,
       (SELECT count(*) FROM skus WHERE brand_id = @brand_id::bigint)::int AS skus,
       (SELECT count(*) FROM takes t WHERE t.brand_id = @brand_id::bigint AND t.kind IN ('video', 'image')
          AND NOT EXISTS (SELECT 1 FROM take_reviews r WHERE r.take_id = t.id))::int AS takes_waiting_for_qc,
       EXISTS (SELECT 1 FROM voice_versions v WHERE v.brand_id = @brand_id::bigint AND v.purge_state = 'available'
          AND v.provider_voice_id IS NOT NULL)::boolean AS has_voice,
       (SELECT count(DISTINCT v.scene_id) >= 2 FROM scene_versions v WHERE v.brand_id = @brand_id::bigint
          AND v.purge_state = 'available')::boolean AS has_test_scenes,
       EXISTS (SELECT 1 FROM reference_files r WHERE r.brand_id = @brand_id::bigint AND r.kind = 'image'
          AND r.purge_state = 'available')::boolean AS has_sku_photo,
       EXISTS (SELECT 1 FROM approved_claims c WHERE c.brand_id = @brand_id::bigint AND c.revoked_at IS NULL
          AND (SELECT v.valid_until FROM approved_claim_versions v WHERE v.claim_id = c.id ORDER BY v.version DESC LIMIT 1) > @now::timestamptz)::boolean AS has_claim,
       EXISTS (SELECT 1 FROM brand_accounts a WHERE a.brand_id = @brand_id::bigint)::boolean AS has_account;

-- name: ListBrandRunningVariants :many
-- The Brand's Variants in production, newest first: the latest Storyboard Version is locked and has no Video Version yet.
-- A draft is no part of it. variants_in_production counts all such rows, past the limit.
-- shortcut: the first 20 only and no paging; page it when a Brand runs more Variants than an overview can list.
WITH latest AS (
    SELECT DISTINCT ON (sv.variant_id) sv.id, sv.variant_id, sv.locked_at
    FROM storyboard_versions sv
    WHERE sv.brand_id = @brand_id::bigint
    ORDER BY sv.variant_id, sv.version DESC
)
SELECT v.id, v.position, v.ad_id, a.campaign_id, c.name AS campaign_name, a.core_message, l.id AS storyboard_version_id,
       (l.locked_at IS NOT NULL)::boolean AS locked,
       (count(*) OVER ())::int AS variants_in_production
FROM latest l
JOIN variants v ON v.id = l.variant_id AND v.brand_id = @brand_id::bigint
JOIN ads a ON a.id = v.ad_id AND a.brand_id = v.brand_id
JOIN campaigns c ON c.id = a.campaign_id AND c.brand_id = a.brand_id
WHERE l.locked_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM video_versions vv WHERE vv.storyboard_version_id = l.id)
ORDER BY v.id DESC
LIMIT 20;

-- name: ListBrandOverviewSKUs :many
-- The Brand's SKUs by name for the overview panel, with the Product and the newest image Reference Version as thumbnail
-- (0 when it has none).
-- shortcut: the first 6 only and no paging; the full list is the Product page.
SELECT s.id, s.name, p.name AS product_name,
       COALESCE((SELECT max(r.version) FROM reference_files r WHERE r.sku_id = s.id AND r.kind = 'image'), 0)::int AS reference_version
FROM skus s
JOIN products p ON p.id = s.product_id AND p.brand_id = s.brand_id
WHERE s.brand_id = @brand_id::bigint
ORDER BY lower(s.name), s.id
LIMIT 6;
