-- name: SetStoryboardVersionLocked :exec
UPDATE storyboard_versions SET locked_at = @locked_at, locked_by = @locked_by
WHERE id = @id AND brand_id = @brand_id AND locked_at IS NULL;

-- name: CountLockedStoryboardUses :one
-- How many locked Storyboard Versions list the Shot: above zero, the Shot is used and its specification is never edited.
SELECT count(*) FROM storyboard_shots ss
JOIN storyboard_versions v ON v.id = ss.storyboard_version_id
WHERE ss.shot_id = @shot_id AND ss.brand_id = @brand_id AND v.locked_at IS NOT NULL;

-- name: ForkShot :one
-- A new Shot, owned by @variant_id, that records @id as its parent. The caller then writes the changed specification.
INSERT INTO shots (brand_id, ad_id, variant_id, parent_shot_id, role, duration_seconds, framing, action, dialogue, audio_mode,
                   production_route, route_chosen, sku_id, sku_asset_id, scene_version_id)
SELECT s.brand_id, s.ad_id, @variant_id::bigint, s.id, s.role, s.duration_seconds, s.framing, s.action, s.dialogue, s.audio_mode,
       s.production_route, s.route_chosen, s.sku_id, s.sku_asset_id, s.scene_version_id
FROM shots s WHERE s.id = @id AND s.brand_id = @brand_id
RETURNING id;

-- name: ReplaceStoryboardShot :exec
-- Points one place of a draft Storyboard Version at another Shot; other versions keep the Shot they list.
UPDATE storyboard_shots SET shot_id = @new_shot_id
WHERE storyboard_version_id = @version_id AND brand_id = @brand_id AND shot_id = @shot_id;

-- name: CountBrandClaims :one
SELECT count(*) FROM approved_claims WHERE brand_id = @brand_id AND id = ANY(@ids::bigint[]);

-- name: DeleteShotClaims :exec
DELETE FROM shot_claims WHERE shot_id = @shot_id AND brand_id = @brand_id;

-- name: ListStoryboardShotClaims :many
-- The Approved Claims each Shot of the version cites, with the text of the Claim's newest version.
SELECT c.shot_id, c.claim_id,
       (SELECT v.text FROM approved_claim_versions v WHERE v.claim_id = c.claim_id ORDER BY v.version DESC LIMIT 1)::text AS text
FROM shot_claims c
WHERE c.brand_id = @brand_id
  AND c.shot_id IN (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = @version_id AND brand_id = @brand_id)
ORDER BY c.shot_id, c.claim_id;

-- name: ListShotClaimChoices :many
-- The Brand's Approved Claims that are not revoked, with the text of their newest version.
SELECT c.id, (SELECT v.text FROM approved_claim_versions v WHERE v.claim_id = c.id ORDER BY v.version DESC LIMIT 1)::text AS text
FROM approved_claims c WHERE c.brand_id = @brand_id AND c.revoked_at IS NULL ORDER BY c.id DESC;

-- name: ListSiblingHooksAndCTAs :many
-- The hook and CTA Shots of the latest Storyboard Version of every other Variant of the Ad.
SELECT v.position AS variant_position, s.role, s.action, s.dialogue
FROM variants v
JOIN storyboard_versions sv ON sv.variant_id = v.id AND sv.version = (SELECT max(x.version) FROM storyboard_versions x WHERE x.variant_id = v.id)
JOIN storyboard_shots ss ON ss.storyboard_version_id = sv.id
JOIN shots s ON s.id = ss.shot_id
WHERE v.ad_id = @ad_id AND v.brand_id = @brand_id AND v.id <> @variant_id AND s.role IN ('hook', 'cta')
ORDER BY v.position, ss.position;

-- name: ListChargedShotIDs :many
-- The Shots of the version that another locked version already produces. For a locked version, only a version locked
-- before it counts; for a draft (locked_at null), any locked version does.
SELECT ss.shot_id FROM storyboard_shots ss
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id
  AND EXISTS (
    SELECT 1 FROM storyboard_shots x JOIN storyboard_versions xv ON xv.id = x.storyboard_version_id
    WHERE x.shot_id = ss.shot_id AND xv.id <> @version_id AND xv.locked_at IS NOT NULL
      AND (sqlc.narg('locked_at')::timestamptz IS NULL OR (xv.locked_at, xv.id) < (sqlc.narg('locked_at')::timestamptz, @version_id::bigint)));

-- name: CopyShotClaims :exec
INSERT INTO shot_claims (shot_id, brand_id, claim_id)
SELECT @new_shot_id::bigint, c.brand_id, c.claim_id FROM shot_claims c WHERE c.shot_id = @shot_id AND c.brand_id = @brand_id;

-- name: LockShot :one
SELECT version FROM shots WHERE id = @id AND brand_id = @brand_id FOR NO KEY UPDATE;

-- name: LockStoryboardShots :exec
SELECT s.id FROM shots s
WHERE s.brand_id = @brand_id AND s.id IN (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = @version_id)
ORDER BY s.id FOR NO KEY UPDATE OF s;
