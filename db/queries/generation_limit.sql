-- name: GetVersionShotAttribution :one
-- The Variant and Campaign a regeneration of a Shot is attributed to: those of the locked Storyboard Version it is asked from.
SELECT v.variant_id, a.campaign_id
FROM storyboard_versions v
JOIN storyboard_shots ss ON ss.storyboard_version_id = v.id AND ss.brand_id = v.brand_id
JOIN variants va ON va.id = v.variant_id AND va.brand_id = v.brand_id
JOIN ads a ON a.id = va.ad_id
WHERE v.id = @version_id AND v.brand_id = @brand_id AND ss.shot_id = @shot_id AND v.locked_at IS NOT NULL;

-- name: LockShotForAttempt :one
-- Serializes the attempts of one Shot, so the limit is checked against every attempt already counted.
SELECT id FROM shots WHERE id = @id AND brand_id = @brand_id FOR NO KEY UPDATE;

-- name: CountShotAttempts :one
-- Every Render Job of the Shot in the given steps is an attempt, failed ones included.
SELECT count(*)::int AS attempts,
       (count(*) FILTER (WHERE status NOT IN ('succeeded', 'failed', 'cancelled')))::int AS in_flight
FROM render_jobs WHERE shot_id = @shot_id AND step = ANY(@steps::text[]);

-- name: GetShotLimitExtra :one
SELECT COALESCE((SELECT extra_attempts FROM shot_limits WHERE shot_id = @shot_id AND step = @step), 0)::int AS extra;

-- name: StopShotAtLimit :execrows
-- 1 when the Shot was running and is now stopped, 0 when it was already waiting for an extension.
INSERT INTO shot_limits (shot_id, brand_id, step, awaiting_extension, version_id)
VALUES (@shot_id, @brand_id, @step, true, @version_id)
ON CONFLICT (shot_id, step) DO UPDATE SET awaiting_extension = true, version_id = EXCLUDED.version_id, updated_at = now()
WHERE NOT shot_limits.awaiting_extension;

-- name: ExtendShotLimit :one
-- Adds attempts to a Shot that waits for them and returns the Storyboard Version it was asked from; no row when it does not wait.
UPDATE shot_limits SET extra_attempts = extra_attempts + @attempts, awaiting_extension = false, updated_at = now()
WHERE shot_id = @shot_id AND brand_id = @brand_id AND step = @step AND awaiting_extension
RETURNING version_id;

-- name: NotifyEditorsOfLimit :exec
INSERT INTO notifications (user_id, brand_id, kind, shot_id, version_id, step)
SELECT DISTINCT ba.user_id, @brand_id::bigint, 'generation_limit_reached', @shot_id::bigint, @version_id::bigint, @step::text
FROM brand_assignments ba
JOIN users u ON u.id = ba.user_id AND u.disabled_at IS NULL
WHERE ba.brand_id = @brand_id::bigint AND ba.role = 'editor';

-- name: ResolveLimitNotifications :exec
UPDATE notifications SET read_at = now()
WHERE shot_id = @shot_id::bigint AND step = @step::text AND kind = 'generation_limit_reached' AND read_at IS NULL;

-- name: ListVersionShotLimits :many
SELECT sl.shot_id, sl.step, sl.extra_attempts, sl.awaiting_extension FROM shot_limits sl
JOIN storyboard_shots ss ON ss.shot_id = sl.shot_id AND ss.brand_id = sl.brand_id
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id;

-- name: ListNotifications :many
-- A person's newest notifications, only for Brands they are still assigned to (an Agency Admin sees every Brand). A limit notice points at
-- its Shot; a Purge Deadline reminder at a Video Version, reached through the Storyboard Version that holds it.
SELECT n.id, n.kind, n.brand_id, b.name AS brand_name, n.shot_id, n.version_id, n.step, n.video_version_id, n.stage, n.created_at, n.read_at,
       c.id AS campaign_id, c.name AS campaign_name, a.id AS ad_id, v.id AS variant_id, v.position AS variant_position, ss.position AS shot_position,
       vv.version AS video_version
FROM notifications n
JOIN brands b ON b.id = n.brand_id
LEFT JOIN video_versions vv ON vv.id = n.video_version_id
JOIN storyboard_versions sv ON sv.id = COALESCE(n.version_id, vv.storyboard_version_id)
JOIN variants v ON v.id = sv.variant_id
JOIN ads a ON a.id = v.ad_id
JOIN campaigns c ON c.id = a.campaign_id
LEFT JOIN storyboard_shots ss ON ss.storyboard_version_id = n.version_id AND ss.shot_id = n.shot_id
WHERE n.user_id = @user_id AND (@sees_every_brand::boolean OR EXISTS (SELECT 1 FROM brand_assignments ba WHERE ba.user_id = n.user_id AND ba.brand_id = n.brand_id))
ORDER BY n.id DESC
LIMIT 20;

-- name: CountUnreadNotifications :one
SELECT count(*)::int FROM notifications n
WHERE n.user_id = @user_id AND n.read_at IS NULL
  AND (@sees_every_brand::boolean OR EXISTS (SELECT 1 FROM brand_assignments ba WHERE ba.user_id = n.user_id AND ba.brand_id = n.brand_id));

-- name: MarkNotificationRead :execrows
UPDATE notifications SET read_at = COALESCE(read_at, now()) WHERE id = @id AND user_id = @user_id;
