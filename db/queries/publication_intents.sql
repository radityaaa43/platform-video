-- name: GetVersionPublishContext :one
-- Everything revalidation and a send need to know about one Publication Package version: where it stands in Approval, the
-- Final Video QC result of its video, and the account with the expiry of its token (NULL when the account has none).
SELECT pv.id AS version_id, pv.package_id, pv.version, pv.status AS version_status, pv.caption, pv.cover_ms,
       COALESCE(m.approval_and_qc_required, true)::boolean AS approval_required,
       EXISTS (SELECT 1 FROM package_approvals d WHERE d.package_version_id = pv.id AND d.brand_id = pv.brand_id AND d.decision = 'revision_requested')::boolean AS revised,
       EXISTS (SELECT 1 FROM package_approvals d WHERE d.package_version_id = pv.id AND d.brand_id = pv.brand_id AND d.completes)::boolean AS approved,
       vv.id AS video_version_id, vv.uri AS video_uri, vv.storyboard_version_id, vv.purge_state AS video_purge_state, vv.manifest AS video_manifest,
       a.id AS account_id, a.channel, a.mode, c.token_expires_at,
       r.result AS final_qc_result
FROM publication_package_versions pv
JOIN publication_packages p ON p.id = pv.package_id AND p.brand_id = pv.brand_id
JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
JOIN brand_accounts a ON a.id = p.account_id AND a.brand_id = p.brand_id
LEFT JOIN brand_mandate_versions m ON m.id = pv.mandate_id AND m.brand_id = pv.brand_id
LEFT JOIN brand_account_connections c ON c.account_id = a.id AND c.brand_id = a.brand_id
LEFT JOIN video_version_reviews r ON r.video_version_id = vv.id AND r.brand_id = vv.brand_id
WHERE pv.id = @version_id AND pv.brand_id = @brand_id;

-- name: ListPublishedClaims :many
-- The (Approved Claim, SKU) pairs a video says: each Claim its package version cites, for every SKU of the video (a caption must
-- hold for all of them), and each Claim a Shot cites, for that Shot's SKU.
SELECT pc.claim_id, k.sku_id
FROM publication_package_claims pc
CROSS JOIN LATERAL (
    SELECT DISTINCT s.sku_id FROM storyboard_shots ss JOIN shots s ON s.id = ss.shot_id AND s.brand_id = ss.brand_id
    WHERE ss.storyboard_version_id = @storyboard_version_id AND ss.brand_id = @brand_id AND s.sku_id IS NOT NULL
) k
WHERE pc.package_version_id = @version_id AND pc.brand_id = @brand_id
UNION
SELECT sc.claim_id, s.sku_id
FROM storyboard_shots ss
JOIN shots s ON s.id = ss.shot_id AND s.brand_id = ss.brand_id
JOIN shot_claims sc ON sc.shot_id = ss.shot_id AND sc.brand_id = ss.brand_id
WHERE ss.storyboard_version_id = @storyboard_version_id AND ss.brand_id = @brand_id AND s.sku_id IS NOT NULL;

-- name: CountLapsedAgencyGrants :one
-- How many Agency-owned assets the video uses (the Ad's Character, and the Voice its Character Version pinned) that the Brand
-- holds no valid Usage Grant for at @now: a grant that was revoked, has not started or has ended does not count.
SELECT count(*) FROM (
    SELECT 'character'::text AS kind, ch.id AS asset_id
    FROM storyboard_versions sv
    JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
    JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id
    JOIN character_versions cv ON cv.id = ad.character_version_id
    JOIN characters ch ON ch.id = cv.character_id
    WHERE sv.id = @storyboard_version_id AND sv.brand_id = @brand_id AND ch.brand_id IS NULL
    UNION
    SELECT 'voice'::text, vo.id
    FROM storyboard_versions sv
    JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
    JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id
    JOIN character_checks cc ON cc.character_version_id = ad.character_version_id AND cc.check_key = 'voice_version'
    JOIN voice_versions vv ON vv.id = cc.voice_version_id
    JOIN voices vo ON vo.id = vv.voice_id
    WHERE sv.id = @storyboard_version_id AND sv.brand_id = @brand_id AND vo.brand_id IS NULL
) used
WHERE NOT EXISTS (
    SELECT 1 FROM usage_grants g
    WHERE g.brand_id = @brand_id AND g.asset_kind = used.kind AND g.asset_id = used.asset_id
      AND g.revoked_at IS NULL AND g.valid_from <= @now::timestamptz AND @now::timestamptz < g.valid_until
);

-- name: InsertIntent :one
-- A unique violation (the version has a live intent) is the caller's "already scheduled".
INSERT INTO publication_intents (brand_id, package_id, package_version_id, account_id, local_time, time_zone, scheduled_at, created_by)
VALUES (@brand_id, @package_id, @package_version_id, @account_id, @local_time, @time_zone, @scheduled_at, @created_by)
RETURNING id;

-- name: InsertAutomaticIntent :one
-- Auto Publication's intent (ADR-0012). No row comes back when the version already has an automatic intent, or a live one a
-- Publisher made: nothing is scheduled twice.
INSERT INTO publication_intents (brand_id, package_id, package_version_id, account_id, local_time, time_zone, scheduled_at, created_by, automatic)
VALUES (@brand_id, @package_id, @package_version_id, @account_id, @local_time, @time_zone, @scheduled_at, @created_by, true)
ON CONFLICT DO NOTHING
RETURNING id;

-- name: GetIntent :one
-- With the channel of its account, which says which adapter works the intent.
SELECT i.id, i.brand_id, i.package_id, i.package_version_id, i.account_id, i.scheduled_at, i.status, i.external_ref, i.external_post_id, i.reschedules, a.channel
FROM publication_intents i JOIN brand_accounts a ON a.id = i.account_id AND a.brand_id = i.brand_id
WHERE i.id = @id;

-- name: LockIntent :one
-- Serialises the worker, a retry, a move, a cancellation and the sweep on one intent.
SELECT id, brand_id, package_id, package_version_id, account_id, scheduled_at, status, external_ref, external_post_id, reschedules
FROM publication_intents WHERE id = @id AND brand_id = @brand_id FOR UPDATE;

-- name: TransitionIntent :execrows
-- Moves an intent to a status only from one of the given ones, so a late or repeated worker changes nothing.
UPDATE publication_intents
SET status = @to_status::text,
    external_ref = COALESCE(sqlc.narg('external_ref')::text, external_ref),
    external_post_id = COALESCE(sqlc.narg('external_post_id')::text, external_post_id),
    published_at = CASE WHEN @to_status::text = 'published' THEN @now::timestamptz ELSE published_at END,
    updated_at = @now::timestamptz
WHERE id = @id AND brand_id = @brand_id AND status = ANY(@from_statuses::text[]);

-- name: RescheduleIntent :one
-- Moves a scheduled intent to another time and counts the move, which outdates the job queued for the old one.
UPDATE publication_intents
SET local_time = @local_time, time_zone = @time_zone, scheduled_at = @scheduled_at, reschedules = reschedules + 1, updated_at = @now::timestamptz
WHERE id = @id AND brand_id = @brand_id AND status = 'scheduled'
RETURNING reschedules;

-- name: InsertAttempt :one
-- The next attempt of the intent, written before the channel is called.
INSERT INTO publication_attempts (brand_id, intent_id, attempt, operation_id, started_at)
SELECT @brand_id, @intent_id, COALESCE(max(attempt), 0) + 1, @operation_id, @now::timestamptz
FROM publication_attempts WHERE intent_id = @intent_id AND brand_id = @brand_id
RETURNING id, attempt;

-- name: GetLatestAttempt :one
SELECT id, attempt, outcome, external_ref FROM publication_attempts WHERE intent_id = @intent_id AND brand_id = @brand_id ORDER BY attempt DESC LIMIT 1;

-- name: FinishAttempt :execrows
-- Sets the outcome of an attempt that has none (a send in doubt, 'unknown', may still be settled to 'accepted').
UPDATE publication_attempts SET outcome = @outcome, external_ref = COALESCE(sqlc.narg('external_ref')::text, external_ref), finished_at = COALESCE(finished_at, @now::timestamptz)
WHERE id = @id AND brand_id = @brand_id AND (outcome IS NULL OR outcome = 'unknown');

-- name: ListAttempts :many
SELECT intent_id, attempt, operation_id, outcome, started_at, finished_at
FROM publication_attempts WHERE brand_id = @brand_id AND intent_id = ANY(@intent_ids::bigint[]) ORDER BY intent_id, attempt;

-- name: InsertHold :exec
INSERT INTO publication_holds (brand_id, intent_id, reason) VALUES (@brand_id, @intent_id, @reason) ON CONFLICT (intent_id, reason) DO NOTHING;

-- name: ListHolds :many
SELECT intent_id, reason, created_at FROM publication_holds WHERE brand_id = @brand_id AND intent_id = ANY(@intent_ids::bigint[]) ORDER BY intent_id, id;

-- name: InsertTakedownTask :one
-- No row comes back when the intent has a task already, open or done.
INSERT INTO takedown_tasks (brand_id, intent_id, reasons, external_post_id)
VALUES (@brand_id, @intent_id, @reasons::text[], @external_post_id)
ON CONFLICT (intent_id) DO NOTHING
RETURNING id;

-- name: ListTakedownTasks :many
SELECT id, intent_id, reasons, external_post_id, status, created_at, completed_at
FROM takedown_tasks WHERE brand_id = @brand_id AND intent_id = ANY(@intent_ids::bigint[]) ORDER BY intent_id, id;

-- name: CompleteTakedownTask :one
-- Marks an open task done; no row comes back for a task that is done already or belongs to another Brand.
UPDATE takedown_tasks SET status = 'done', completed_by = @completed_by, completed_at = @now::timestamptz
WHERE id = @id AND brand_id = @brand_id AND status = 'open'
RETURNING id, intent_id;

-- name: GetTakedownTask :one
SELECT id, intent_id, status FROM takedown_tasks WHERE id = @id AND brand_id = @brand_id;

-- name: ListLiveIntents :many
-- The intents whose post is on its way, live or possibly live (uncertain), or whose package waits for an upload (upload_ready), and that have no Takedown Task yet: the ones whose rights and claims the sweep
-- checks again. brand_id 0 means every Brand.
SELECT i.id, i.brand_id FROM publication_intents i
WHERE i.status IN ('upload_ready', 'sent', 'published', 'uncertain') AND (@brand_id::bigint = 0 OR i.brand_id = @brand_id::bigint)
  AND NOT EXISTS (SELECT 1 FROM takedown_tasks t WHERE t.intent_id = i.id)
ORDER BY i.id;

-- name: ListIntents :many
-- The Brand's intents, newest first, with the account and the Variant each is of; narrowed to one intent when asked.
-- shortcut: the first 200, no paging; page it when a Brand outgrows that.
SELECT i.id, i.package_id, i.package_version_id, pv.version, i.account_id, a.channel, a.handle, i.local_time, i.time_zone, i.scheduled_at,
       i.status, i.external_post_id, i.created_at, i.published_at, i.automatic,
       var.id AS variant_id, var.position AS variant_position, ad.id AS ad_id, ad.core_message, ca.id AS campaign_id, ca.name AS campaign_name
FROM publication_intents i
JOIN publication_package_versions pv ON pv.id = i.package_version_id AND pv.brand_id = i.brand_id
JOIN publication_packages p ON p.id = i.package_id AND p.brand_id = i.brand_id
JOIN brand_accounts a ON a.id = i.account_id AND a.brand_id = i.brand_id
JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id AND sv.brand_id = vv.brand_id
JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id
JOIN campaigns ca ON ca.id = ad.campaign_id AND ca.brand_id = ad.brand_id
WHERE i.brand_id = @brand_id AND (sqlc.narg('intent_id')::bigint IS NULL OR i.id = sqlc.narg('intent_id'))
ORDER BY i.id DESC
LIMIT 200;

-- name: InsertManualProof :exec
-- The evidence of a post a person made by hand. One per intent: a second one is a unique violation.
INSERT INTO manual_upload_proofs (brand_id, intent_id, post_link, posted_at, recorded_by)
VALUES (@brand_id, @intent_id, @post_link, @posted_at, @recorded_by);

-- name: PublishIntentWithProof :execrows
-- An upload-ready intent becomes published, with the proof's link as its post and the time the person posted it. No row moves
-- for an intent in any other status.
UPDATE publication_intents
SET status = 'published', external_post_id = @post_link, published_at = @posted_at, updated_at = @now
WHERE id = @id AND brand_id = @brand_id AND status = 'upload_ready';

-- name: ListManualProofs :many
SELECT intent_id, post_link, posted_at, recorded_at FROM manual_upload_proofs
WHERE brand_id = @brand_id AND intent_id = ANY(@intent_ids::bigint[]) ORDER BY intent_id;
