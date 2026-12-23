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

-- name: NotifyHandoff :exec
-- One notification for each of @user_ids who is still active, about the one subject given. Someone already told of the same event is skipped by
-- notifications_handoff_key. A failed Take is shown in the Variant that asked for it, as in the QC queue (ListTakeQCQueue). An approved version
-- that Auto Publication scheduled in the same transaction waits for nobody, so its approval tells nobody.
INSERT INTO notifications (user_id, brand_id, kind, take_id, shot_id, version_id, video_version_id, package_version_id, intent_id)
SELECT u.id, @brand_id::bigint, @kind::text, sqlc.narg(take_id)::bigint, s.shot_id, s.version_id, sqlc.narg(video_version_id)::bigint, sqlc.narg(package_version_id)::bigint, sqlc.narg(intent_id)::bigint
FROM users u
LEFT JOIN LATERAL (
    SELECT ss.shot_id, sv.id AS version_id
    FROM takes t
    LEFT JOIN render_jobs j ON j.id = t.render_job_id
    JOIN storyboard_shots ss ON ss.shot_id = t.shot_id
    JOIN storyboard_versions sv ON sv.id = ss.storyboard_version_id
    WHERE t.id = sqlc.narg(take_id)::bigint
    ORDER BY (sv.variant_id = j.variant_id) DESC, sv.version DESC, sv.id
    LIMIT 1
) s ON true
WHERE u.id = ANY(@user_ids::bigint[]) AND u.disabled_at IS NULL
  AND (@kind::text <> 'package_to_schedule' OR NOT EXISTS (SELECT 1 FROM publication_intents i WHERE i.package_version_id = sqlc.narg(package_version_id)::bigint))
ON CONFLICT DO NOTHING;

-- name: ListNotifications :many
-- A person's newest notifications, only for Brands they are still assigned to (an Agency Admin sees every Brand). A limit notice and a failed
-- Take point at their Shot; every other kind at a Video Version, a package or a Publication Intent, reached through the Storyboard Version
-- that holds it. @unread_limits keeps only the unread limit notices, so other notifications never push one out of the work queue.
SELECT n.id, n.kind, n.brand_id, b.name AS brand_name, n.shot_id, n.version_id, n.step, n.video_version_id, n.stage, n.created_at, n.read_at,
       c.id AS campaign_id, c.name AS campaign_name, a.id AS ad_id, v.id AS variant_id, v.position AS variant_position, ss.position AS shot_position,
       vv.version AS video_version, p.id AS package_id, n.intent_id, ac.channel, ac.handle AS account_handle
FROM notifications n
JOIN brands b ON b.id = n.brand_id
LEFT JOIN publication_intents i ON i.id = n.intent_id
LEFT JOIN publication_package_versions pv ON pv.id = COALESCE(n.package_version_id, i.package_version_id)
LEFT JOIN publication_packages p ON p.id = pv.package_id
LEFT JOIN brand_accounts ac ON ac.id = p.account_id
LEFT JOIN video_versions vv ON vv.id = COALESCE(n.video_version_id, p.video_version_id)
JOIN storyboard_versions sv ON sv.id = COALESCE(n.version_id, vv.storyboard_version_id)
JOIN variants v ON v.id = sv.variant_id
JOIN ads a ON a.id = v.ad_id
JOIN campaigns c ON c.id = a.campaign_id
LEFT JOIN storyboard_shots ss ON ss.storyboard_version_id = n.version_id AND ss.shot_id = n.shot_id
WHERE n.user_id = @user_id AND (@sees_every_brand::boolean OR EXISTS (SELECT 1 FROM brand_assignments ba WHERE ba.user_id = n.user_id AND ba.brand_id = n.brand_id))
  AND (NOT @unread_limits::boolean OR n.kind = 'generation_limit_reached' AND n.read_at IS NULL)
ORDER BY n.id DESC
LIMIT 20;

-- name: CountUnreadNotifications :one
SELECT count(*)::int FROM notifications n
WHERE n.user_id = @user_id AND n.read_at IS NULL
  AND (@sees_every_brand::boolean OR EXISTS (SELECT 1 FROM brand_assignments ba WHERE ba.user_id = n.user_id AND ba.brand_id = n.brand_id));

-- name: MarkNotificationRead :execrows
UPDATE notifications SET read_at = COALESCE(read_at, now()) WHERE id = @id AND user_id = @user_id;
