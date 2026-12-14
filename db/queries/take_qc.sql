-- name: ListTakeQCQueue :many
-- The video Takes still waiting for human QC in the Brands where @user_id holds one of @roles, oldest first. The Brand
-- scope is part of the query, so no row of another Brand is ever read. creator_id is who asked for the Take (the person
-- who locked the version, or who imported the clip): Segregation of Duties compares it with the reviewer.
-- shortcut: the first 100 only and no keyset paging; page it when a reviewer's queue outgrows that.
WITH my_brands AS (
    SELECT DISTINCT brand_id FROM brand_assignments WHERE user_id = @user_id::bigint AND role = ANY(@roles::text[])
)
SELECT t.id, t.brand_id, b.name AS brand_name, cl.name AS client_name, t.shot_id, t.source, t.duration_ms, t.created_at,
       s.role AS shot_role, s.framing, s.action, s.dialogue, s.duration_seconds,
       a.core_message, ca.name AS campaign_name,
       COALESCE(t.imported_by, j.requested_by, 0)::bigint AS creator_id,
       m.segregation_of_duties
FROM takes t
JOIN my_brands mb ON mb.brand_id = t.brand_id
JOIN brands b ON b.id = t.brand_id
JOIN clients cl ON cl.id = b.client_id
JOIN shots s ON s.id = t.shot_id AND s.brand_id = t.brand_id
JOIN ads a ON a.id = s.ad_id AND a.brand_id = s.brand_id
JOIN campaigns ca ON ca.id = a.campaign_id AND ca.brand_id = a.brand_id
LEFT JOIN render_jobs j ON j.id = t.render_job_id
JOIN LATERAL (
    SELECT v.segregation_of_duties FROM brand_mandate_versions v WHERE v.brand_id = t.brand_id ORDER BY v.version DESC LIMIT 1
) m ON true
WHERE t.kind = 'video' AND NOT EXISTS (SELECT 1 FROM take_reviews r WHERE r.take_id = t.id)
ORDER BY t.id
LIMIT 100;

-- name: GetTakeForReview :one
SELECT t.id, t.kind, t.shot_id, COALESCE(t.imported_by, j.requested_by, 0)::bigint AS creator_id
FROM takes t LEFT JOIN render_jobs j ON j.id = t.render_job_id
WHERE t.id = @id AND t.brand_id = @brand_id AND t.shot_id IS NOT NULL;

-- name: InsertTakeReview :one
-- Returns pgx.ErrNoRows when the Take was reviewed already.
INSERT INTO take_reviews (take_id, brand_id, kind, result, reviewer_id, mandate_version_id, notes)
VALUES (@take_id, @brand_id, 'human', @result, @reviewer_id, @mandate_version_id, @notes)
ON CONFLICT (take_id) DO NOTHING
RETURNING id, created_at;

-- name: InsertTakeReviewAspect :exec
INSERT INTO take_review_aspects (review_id, aspect, result) VALUES (@review_id, @aspect, @result);

-- name: GetSelectedTakeID :one
SELECT take_id FROM selected_takes WHERE shot_id = @shot_id AND brand_id = @brand_id;

-- name: SetSelectedTake :one
-- The foreign key to take_reviews refuses a Take whose review is not PASS (foreign_key_violation).
INSERT INTO selected_takes (shot_id, brand_id, take_id, selected_by)
VALUES (@shot_id, @brand_id, @take_id, @selected_by)
ON CONFLICT (shot_id) DO UPDATE SET take_id = EXCLUDED.take_id, selected_by = EXCLUDED.selected_by, selected_at = now()
RETURNING selected_at;

-- name: GetTakeReviewResult :one
SELECT result FROM take_reviews WHERE take_id = @take_id AND brand_id = @brand_id;

-- name: ListVersionTakeQC :many
-- The QC result ('' when not reviewed) and Selected Take flag of every Take of the Shots a Storyboard Version lists.
SELECT t.id, COALESCE(r.result, '')::text AS qc, (st.take_id IS NOT NULL)::boolean AS selected
FROM takes t
LEFT JOIN take_reviews r ON r.take_id = t.id
LEFT JOIN selected_takes st ON st.take_id = t.id
WHERE t.brand_id = @brand_id
  AND t.shot_id IN (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = @version_id AND brand_id = @brand_id);
