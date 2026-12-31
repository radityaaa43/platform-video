-- name: ListTakeQCQueue :many
-- The video Takes and keyframe stills still waiting for human QC in the Brands where @user_id holds one of @roles, oldest first. The Brand
-- scope is part of the query, so no row of another Brand is ever read. creator_id is who asked for the Take (the person
-- who locked the version, or who imported the clip; 0 when nothing recorded who): Segregation of Duties compares it with the
-- reviewer and refuses when it is 0. shot_position and variant_position name the Shot as the Variant page does, in the
-- Variant that asked for the Take (for a Shot shared by Variants: the latest Storyboard Version that lists it). take_number
-- counts the Shot's Takes of the same kind, oldest first, as the Variant page does for video Takes. talking is true for a Take of a Talking Shot, the
-- only one lip-sync applies to. The Character Version and the SKU reference file are the ones the Ad and the Shot pinned, never the
-- latest. portrait_id is 0 when the Brand may not open the portrait (an Agency-owned Character, ADR-0008) or it was Purged;
-- reference_version is 0 when the Shot pins no SKU reference.
-- shortcut: the first 100 only (101 are read, to know whether more wait) and no keyset paging; page it when a reviewer's queue outgrows that.
WITH my_brands AS (
    SELECT DISTINCT brand_id FROM brand_assignments WHERE user_id = @user_id::bigint AND role = ANY(@roles::text[])
)
SELECT t.id, t.kind, t.brand_id, b.name AS brand_name, cl.name AS client_name, t.shot_id, t.source, t.duration_ms, t.created_at, t.poster_uri,
       s.role AS shot_role, s.framing, s.action, s.dialogue, s.duration_seconds,
       a.core_message, ca.name AS campaign_name,
       COALESCE(t.imported_by, j.requested_by, 0)::bigint AS creator_id,
       ((j.step = 'talking_video') IS TRUE)::boolean AS talking,
       COALESCE(p.shot_position, 0)::int AS shot_position, COALESCE(p.variant_position, 0)::int AS variant_position,
       (SELECT count(*) FROM takes t2 WHERE t2.shot_id = t.shot_id AND t2.kind = t.kind AND t2.id <= t.id)::int AS take_number,
       m.segregation_of_duties,
       cv.character_id, ch.name AS character_name, cv.version AS character_version, COALESCE(ci.id, 0)::bigint AS portrait_id,
       COALESCE(rf.sku_id, 0)::bigint AS sku_id, COALESCE(k.name, '')::text AS sku_name, COALESCE(rf.version, 0)::int AS reference_version,
       COALESCE(rf.kind, '')::text AS reference_kind, COALESCE(rf.purge_state = 'available', false)::boolean AS reference_available
FROM takes t
JOIN my_brands mb ON mb.brand_id = t.brand_id
JOIN brands b ON b.id = t.brand_id
JOIN clients cl ON cl.id = b.client_id
JOIN shots s ON s.id = t.shot_id AND s.brand_id = t.brand_id
JOIN ads a ON a.id = s.ad_id AND a.brand_id = s.brand_id
JOIN campaigns ca ON ca.id = a.campaign_id AND ca.brand_id = a.brand_id
JOIN character_versions cv ON cv.id = a.character_version_id
JOIN characters ch ON ch.id = cv.character_id
LEFT JOIN character_images ci ON ci.character_version_id = cv.id AND ci.kind = 'master' AND ci.brand_id = t.brand_id AND ci.purge_state = 'available'
LEFT JOIN reference_files rf ON rf.id = s.sku_asset_id AND rf.brand_id = s.brand_id
LEFT JOIN skus k ON k.id = rf.sku_id
LEFT JOIN render_jobs j ON j.id = t.render_job_id
JOIN LATERAL (
    SELECT v.segregation_of_duties FROM brand_mandate_versions v WHERE v.brand_id = t.brand_id ORDER BY v.version DESC LIMIT 1
) m ON true
LEFT JOIN LATERAL (
    SELECT ss.position AS shot_position, v.position AS variant_position
    FROM storyboard_shots ss
    JOIN storyboard_versions sv ON sv.id = ss.storyboard_version_id
    JOIN variants v ON v.id = sv.variant_id
    WHERE ss.shot_id = t.shot_id
    ORDER BY (v.id = j.variant_id) DESC, sv.version DESC, v.position
    LIMIT 1
) p ON true
WHERE t.kind IN ('video', 'image') AND NOT EXISTS (SELECT 1 FROM take_reviews r WHERE r.take_id = t.id)
ORDER BY t.id
LIMIT 101;

-- name: GetTakeForReview :one
SELECT t.id, t.kind, t.shot_id, COALESCE(t.imported_by, j.requested_by, 0)::bigint AS creator_id, ((j.step = 'talking_video') IS TRUE)::boolean AS talking
FROM takes t LEFT JOIN render_jobs j ON j.id = t.render_job_id
WHERE t.id = @id AND t.brand_id = @brand_id AND t.shot_id IS NOT NULL;

-- name: GetTakeMedia :one
SELECT id, kind, uri, size_bytes, poster_uri FROM takes WHERE id = @id AND brand_id = @brand_id AND kind IN ('video', 'image') AND shot_id IS NOT NULL;

-- name: InsertAutomatedQCHold :execrows
-- One hold per Take or Video Version: Automated QC runs once, so a second insert changes nothing (0 rows).
INSERT INTO automated_qc_holds (brand_id, take_id, video_version_id, aspects, mandate_version_id)
VALUES (@brand_id, sqlc.narg(take_id), sqlc.narg(video_version_id), @aspects::text[], @mandate_version_id)
ON CONFLICT DO NOTHING;

-- name: GetTakeQCMedia :one
-- What Automated QC looks at in a Take: its file and length, the line its Shot speaks, and what it must match: the master
-- portrait and the SKU reference file the Ad and the Shot pinned ('' for one that is missing or Purged). Real Footage shows a
-- licensed actor, who need not match the Character, so it has no portrait.
SELECT t.uri, t.duration_ms, s.dialogue, (s.production_route = 'real_footage')::boolean AS footage, COALESCE(ci.object_key, '')::text AS portrait_key, COALESCE(rf.object_key, '')::text AS product_key
FROM takes t
JOIN shots s ON s.id = t.shot_id
JOIN ads a ON a.id = s.ad_id
LEFT JOIN character_images ci ON ci.character_version_id = a.character_version_id AND ci.kind = 'master' AND ci.purge_state = 'available'
    AND s.production_route <> 'real_footage'
LEFT JOIN reference_files rf ON rf.id = s.sku_asset_id AND rf.brand_id = s.brand_id AND rf.purge_state = 'available'
WHERE t.id = @id AND t.brand_id = @brand_id;

-- name: InsertTakeReview :one
-- Returns pgx.ErrNoRows when the Take was reviewed already.
INSERT INTO take_reviews (take_id, brand_id, kind, result, reviewer_id, mandate_version_id, notes)
VALUES (@take_id, @brand_id, 'human', @result, @reviewer_id, @mandate_version_id, @notes)
ON CONFLICT (take_id) DO NOTHING
RETURNING id, created_at;

-- name: InsertTakeReviewAspect :exec
INSERT INTO take_review_aspects (review_id, aspect, result, reason) VALUES (@review_id, @aspect, @result, @reason);

-- name: GetSelectedTakeID :one
SELECT take_id FROM selected_takes WHERE storyboard_version_id = @version_id AND shot_id = @shot_id AND brand_id = @brand_id;

-- name: ShotHasSelectedTake :one
-- Whether any Storyboard Version that lists the Shot has a Selected Take for it.
SELECT EXISTS (SELECT 1 FROM selected_takes WHERE shot_id = @shot_id AND brand_id = @brand_id)::boolean;

-- name: ListLockedVersionsListingShot :many
-- Those of @version_ids that are locked Storyboard Versions of the Brand listing the Shot: the ones it can be selected in.
SELECT v.id FROM storyboard_versions v
JOIN storyboard_shots ss ON ss.storyboard_version_id = v.id AND ss.shot_id = @shot_id
WHERE v.id = ANY(@version_ids::bigint[]) AND v.brand_id = @brand_id AND v.locked_at IS NOT NULL;

-- name: SetSelectedTake :one
-- The foreign key to take_reviews refuses a Take whose review is not PASS (foreign_key_violation).
INSERT INTO selected_takes (storyboard_version_id, shot_id, brand_id, take_id, selected_by)
VALUES (@version_id, @shot_id, @brand_id, @take_id, @selected_by)
ON CONFLICT (storyboard_version_id, shot_id) DO UPDATE SET take_id = EXCLUDED.take_id, selected_by = EXCLUDED.selected_by, selected_at = now()
RETURNING selected_at;

-- name: GetTakeReviewResult :one
SELECT result FROM take_reviews WHERE take_id = @take_id AND brand_id = @brand_id;

-- name: ListVersionTakeQC :many
-- The QC result ('' when not reviewed), the aspects that failed, the QC Reviewer's notes on a FAIL, why each failed aspect
-- failed (Automated QC's reasons), the aspects an unreviewed Take waits on a QC Reviewer for (Automated QC could not verify
-- them) and Selected Take flag, in this version, of every Take of the Shots it lists.
SELECT t.id, COALESCE(r.result, '')::text AS qc, (st.take_id IS NOT NULL)::boolean AS selected,
       COALESCE((SELECT array_agg(a.aspect ORDER BY a.aspect) FROM take_review_aspects a WHERE a.review_id = r.id AND a.result = 'FAIL'), '{}')::text[] AS failed,
       (CASE WHEN r.result = 'FAIL' THEN r.notes ELSE '' END)::text AS notes,
       COALESCE((SELECT jsonb_object_agg(a.aspect, a.reason) FROM take_review_aspects a WHERE a.review_id = r.id AND a.result = 'FAIL' AND a.reason <> ''), '{}')::jsonb AS reasons,
       COALESCE((SELECT h.aspects FROM automated_qc_holds h WHERE h.take_id = t.id AND r.id IS NULL), '{}')::text[] AS held
FROM takes t
LEFT JOIN take_reviews r ON r.take_id = t.id
LEFT JOIN selected_takes st ON st.take_id = t.id AND st.storyboard_version_id = @version_id
WHERE t.brand_id = @brand_id
  AND t.shot_id IN (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = @version_id AND brand_id = @brand_id);

-- name: ListVersionSiblingSelections :many
-- For each Shot the Storyboard Version lists, the latest locked Storyboard Version of every other Variant that lists it
-- too, with its Selected Take for the Shot (0 when it has none): where an Editor may also use a Take (ADR-0016).
SELECT DISTINCT ON (own.shot_id, va.position) own.shot_id, sv.id AS version_id, sv.version, va.position AS variant_position,
       COALESCE(st.take_id, 0)::bigint AS selected_take_id
FROM storyboard_shots own
JOIN storyboard_versions me ON me.id = own.storyboard_version_id
JOIN storyboard_shots ss ON ss.shot_id = own.shot_id
JOIN storyboard_versions sv ON sv.id = ss.storyboard_version_id AND sv.locked_at IS NOT NULL AND sv.variant_id <> me.variant_id
JOIN variants va ON va.id = sv.variant_id
LEFT JOIN selected_takes st ON st.storyboard_version_id = sv.id AND st.shot_id = own.shot_id
WHERE own.storyboard_version_id = @version_id AND own.brand_id = @brand_id
ORDER BY own.shot_id, va.position, sv.version DESC;

-- name: InsertAutomatedTakeReview :one
-- Automated QC's decision (ADR 0011): kind 'automated' and no reviewer. Returns pgx.ErrNoRows when the Take was reviewed already.
INSERT INTO take_reviews (take_id, brand_id, kind, result, mandate_version_id)
VALUES (@take_id, @brand_id, 'automated', @result, @mandate_version_id)
ON CONFLICT (take_id) DO NOTHING
RETURNING id, created_at;

-- name: SetAutomatedSelectedTakes :many
-- Automated QC's selection, chosen by nobody (ADR 0011, ADR-0016): in every locked Storyboard Version that lists the Shot,
-- each listed Shot without a Selected Take gets its first PASS Take. A version locked after its shared Shots passed so
-- gets them too; a Shot that has a Selected Take in a version keeps it. Returns what was selected where.
INSERT INTO selected_takes (storyboard_version_id, shot_id, brand_id, take_id)
SELECT ss.storyboard_version_id, ss.shot_id, ss.brand_id, first.take_id
FROM storyboard_versions v
JOIN storyboard_shots own ON own.storyboard_version_id = v.id AND own.shot_id = @shot_id
JOIN storyboard_shots ss ON ss.storyboard_version_id = v.id
JOIN LATERAL (
    SELECT t.id AS take_id FROM takes t JOIN take_reviews r ON r.take_id = t.id AND r.result = 'PASS'
    WHERE t.shot_id = ss.shot_id AND t.brand_id = ss.brand_id AND t.kind = 'video'
    ORDER BY t.id LIMIT 1
) first ON true
WHERE v.brand_id = @brand_id AND v.locked_at IS NOT NULL
ON CONFLICT (storyboard_version_id, shot_id) DO NOTHING
RETURNING storyboard_version_id, shot_id, take_id;

-- name: CountShotUnreviewedTakes :one
-- The Shot's video Takes other than @except_id that no QC decision covers yet.
SELECT count(*)::int FROM takes t
WHERE t.shot_id = @shot_id AND t.brand_id = @brand_id AND t.kind = 'video' AND t.id <> @except_id
  AND NOT EXISTS (SELECT 1 FROM take_reviews r WHERE r.take_id = t.id);

-- name: LockBrandSelections :one
-- Serializes the Selected Takes the Automated QC jobs of one Brand set at the same time: each must see the others' committed
-- selections, or the last two Shots of a Variant would each find the other missing and nobody would queue its assembly.
-- NO KEY UPDATE does not block inserts that reference the Brand.
SELECT id FROM brands WHERE id = $1 FOR NO KEY UPDATE;

-- name: CountShotOpenKeyframes :one
-- The Shot's keyframe stills other than @except_id that passed Take QC or still wait for it: while one does, a failed still
-- needs no new attempt.
SELECT count(*)::int FROM takes t
WHERE t.shot_id = @shot_id AND t.brand_id = @brand_id AND t.kind = 'image' AND t.id <> @except_id
  AND NOT EXISTS (SELECT 1 FROM take_reviews r WHERE r.take_id = t.id AND r.result = 'FAIL');

-- name: InsertAutomatedQCCall :one
-- A paid Automated QC call, at its estimate, before it is sent to a Take (take_id) or a Video Version (video_version_id).
INSERT INTO automated_qc_calls (brand_id, take_id, video_version_id, estimated_cost_micros)
VALUES (@brand_id, sqlc.narg(take_id), sqlc.narg(video_version_id), @estimated_cost_micros)
RETURNING id;

-- name: CompleteAutomatedQCCall :exec
-- The actual cost the Provider reported, set once.
UPDATE automated_qc_calls SET actual_cost_micros = @actual_cost_micros, cost_source = 'provider'
WHERE id = @id AND brand_id = @brand_id AND actual_cost_micros IS NULL;
