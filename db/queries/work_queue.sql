-- name: ListDraftStoryboardVersions :many
-- The Storyboard Versions still waiting to be locked, in the Brands where @user_id holds one of @roles. The Brand scope is
-- part of the query, so no row of another Brand is ever read. Newest first.
-- shortcut: the first 50 only and no paging; page it when an Editor's draft list outgrows that.
SELECT sv.id AS version_id, sv.brand_id, b.name AS brand_name, ca.id AS campaign_id, ca.name AS campaign_name,
       a.id AS ad_id, v.id AS variant_id, v.position AS variant_position
FROM storyboard_versions sv
JOIN variants v ON v.id = sv.variant_id
JOIN ads a ON a.id = v.ad_id
JOIN campaigns ca ON ca.id = a.campaign_id
JOIN brands b ON b.id = sv.brand_id
WHERE sv.locked_at IS NULL
  AND sv.brand_id IN (SELECT ba.brand_id FROM brand_assignments ba WHERE ba.user_id = @user_id::bigint AND ba.role = ANY(@roles::text[]))
ORDER BY sv.id DESC
LIMIT 50;

-- name: ListVariantsWithShotsWithoutPassTake :many
-- Per Variant, how many Shots of its latest Storyboard Version have no video Take with QC PASS (a passed keyframe still is
-- not one), when that version is locked (a draft has no Takes yet and is on the list of drafts). Brand scope as ListDraftStoryboardVersions. Newest first.
-- shortcut: the first 50 only and no paging.
SELECT sv.brand_id, b.name AS brand_name, ca.id AS campaign_id, ca.name AS campaign_name, a.id AS ad_id, v.id AS variant_id,
       v.position AS variant_position, count(*)::int AS shots
FROM storyboard_versions sv
JOIN variants v ON v.id = sv.variant_id
JOIN ads a ON a.id = v.ad_id
JOIN campaigns ca ON ca.id = a.campaign_id
JOIN brands b ON b.id = sv.brand_id
JOIN storyboard_shots ss ON ss.storyboard_version_id = sv.id
WHERE sv.locked_at IS NOT NULL
  AND sv.version = (SELECT max(x.version) FROM storyboard_versions x WHERE x.variant_id = sv.variant_id)
  AND sv.brand_id IN (SELECT ba.brand_id FROM brand_assignments ba WHERE ba.user_id = @user_id::bigint AND ba.role = ANY(@roles::text[]))
  AND NOT EXISTS (
      SELECT 1 FROM takes t JOIN take_reviews r ON r.take_id = t.id AND r.result = 'PASS' WHERE t.shot_id = ss.shot_id AND t.kind = 'video')
GROUP BY sv.id, sv.brand_id, b.name, ca.id, ca.name, a.id, v.id, v.position
ORDER BY sv.id DESC
LIMIT 50;

-- name: ListOverduePurges :many
-- The Video Versions a person was told are past their Purge Deadline (the overdue reminder) and that are not Purged yet.
SELECT vv.id AS video_version_id, vv.version, b.id AS brand_id, b.name AS brand_name, c.id AS campaign_id, c.name AS campaign_name,
       a.id AS ad_id, var.id AS variant_id, var.position AS variant_position
FROM notifications n
JOIN video_versions vv ON vv.id = n.video_version_id
JOIN brands b ON b.id = n.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id
JOIN variants var ON var.id = sv.variant_id
JOIN ads a ON a.id = var.ad_id
JOIN campaigns c ON c.id = a.campaign_id
WHERE n.user_id = @user_id AND n.kind = 'purge_deadline' AND n.stage = 'overdue' AND vv.purge_state <> 'purged'
ORDER BY n.id;
