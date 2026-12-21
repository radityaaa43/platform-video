-- name: ListFinalQCQueue :many
-- The Video Versions still waiting for Final Video QC in the Brands where @user_id holds one of @roles, oldest first: every
-- External Finish, and the newest assembled version of each Storyboard Version (an older one was superseded by a changed
-- Selected Take). The Brand scope is part of the query, so no row of another Brand is ever read. creator_id is who uploaded
-- an External Finish (0 for an assembled version, which no person made): Segregation of Duties compares it with the reviewer.
-- shortcut: the first 100 only (101 are read, to know whether more wait) and no keyset paging; page it when a reviewer's queue outgrows that.
WITH my_brands AS (
    SELECT DISTINCT brand_id FROM brand_assignments WHERE user_id = @user_id::bigint AND role = ANY(@roles::text[])
)
SELECT v.id, v.brand_id, b.name AS brand_name, cl.name AS client_name, ca.name AS campaign_name, a.core_message,
       v.storyboard_version_id, v.version, v.origin, v.duration_ms, v.size_bytes, v.manifest, v.created_at, v.poster_uri,
       COALESCE(v.created_by, 0)::bigint AS creator_id, sv.variant_id, var.position AS variant_position,
       m.segregation_of_duties
FROM video_versions v
JOIN my_brands mb ON mb.brand_id = v.brand_id
JOIN brands b ON b.id = v.brand_id
JOIN clients cl ON cl.id = b.client_id
JOIN storyboard_versions sv ON sv.id = v.storyboard_version_id AND sv.brand_id = v.brand_id
JOIN variants var ON var.id = sv.variant_id
JOIN ads a ON a.id = var.ad_id AND a.brand_id = v.brand_id
JOIN campaigns ca ON ca.id = a.campaign_id AND ca.brand_id = a.brand_id
JOIN LATERAL (
    SELECT x.segregation_of_duties FROM brand_mandate_versions x WHERE x.brand_id = v.brand_id ORDER BY x.version DESC LIMIT 1
) m ON true
WHERE NOT EXISTS (SELECT 1 FROM video_version_reviews r WHERE r.video_version_id = v.id) AND v.purge_state = 'available'
  AND (v.origin = 'external' OR NOT EXISTS (
      SELECT 1 FROM video_versions n WHERE n.storyboard_version_id = v.storyboard_version_id AND n.origin = 'assembled' AND n.version > v.version))
ORDER BY v.id
LIMIT 101;

-- name: GetVideoVersionForReview :one
-- superseded: an assembled version whose Selected Takes changed since, so a newer assembled version exists. The queue hides it
-- (ListFinalQCQueue); a review of it would make a stale video packageable, so RecordFinal refuses it too.
SELECT v.id, v.origin, v.storyboard_version_id, COALESCE(v.created_by, 0)::bigint AS creator_id,
       (v.origin = 'assembled' AND EXISTS (
           SELECT 1 FROM video_versions n WHERE n.storyboard_version_id = v.storyboard_version_id AND n.origin = 'assembled' AND n.version > v.version))::boolean AS superseded
FROM video_versions v WHERE v.id = @id AND v.brand_id = @brand_id;

-- name: InsertVideoVersionReview :one
-- Returns pgx.ErrNoRows when the Video Version was reviewed already.
INSERT INTO video_version_reviews (video_version_id, brand_id, kind, result, reviewer_id, mandate_version_id, notes)
VALUES (@video_version_id, @brand_id, 'human', @result, @reviewer_id, @mandate_version_id, @notes)
ON CONFLICT (video_version_id) DO NOTHING
RETURNING id, created_at;

-- name: InsertVideoVersionReviewAspect :exec
INSERT INTO video_version_review_aspects (review_id, aspect, result, reason) VALUES (@review_id, @aspect, @result, @reason);

-- name: ListVersionVideoReviews :many
-- The Final Video QC decisions of the Video Versions of a Storyboard Version, with who made each and the Brand Mandate version.
SELECT r.id, r.video_version_id, r.kind, r.result, r.notes, r.created_at, COALESCE(u.email, '')::text AS reviewer, mv.version AS mandate_version
FROM video_version_reviews r
JOIN video_versions v ON v.id = r.video_version_id AND v.brand_id = r.brand_id
JOIN brand_mandate_versions mv ON mv.id = r.mandate_version_id
LEFT JOIN users u ON u.id = r.reviewer_id
WHERE v.storyboard_version_id = @version_id AND r.brand_id = @brand_id;

-- name: ListVersionVideoReviewAspects :many
SELECT a.review_id, a.aspect, a.result, a.reason
FROM video_version_review_aspects a
JOIN video_version_reviews r ON r.id = a.review_id
JOIN video_versions v ON v.id = r.video_version_id AND v.brand_id = r.brand_id
WHERE v.storyboard_version_id = @version_id AND r.brand_id = @brand_id;

-- name: InsertAutomatedVideoVersionReview :one
-- Automated QC's decision (ADR 0011): kind 'automated' and no reviewer. Returns pgx.ErrNoRows when the Video Version was reviewed already.
INSERT INTO video_version_reviews (video_version_id, brand_id, kind, result, mandate_version_id)
VALUES (@video_version_id, @brand_id, 'automated', @result, @mandate_version_id)
ON CONFLICT (video_version_id) DO NOTHING
RETURNING id, created_at;

-- name: HasVideoVersionReview :one
SELECT EXISTS (SELECT 1 FROM video_version_reviews WHERE video_version_id = @video_version_id AND brand_id = @brand_id);
