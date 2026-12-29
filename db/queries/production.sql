-- name: CreateShotRenderJob :one
-- A Render Job of automatic production. Returns pgx.ErrNoRows when the operation ID exists: a shared Shot is produced
-- once, and cost never caps a job, so its ceiling is its own estimate.
INSERT INTO render_jobs (operation_id, step, provider, status, input, input_checksum, live, estimated_cost_micros,
                         max_cost_micros, brand_id, campaign_id, variant_id, shot_id, requested_by)
VALUES (@operation_id, @step, @provider, 'queued', @input, @input_checksum, false, @estimated_micros, @estimated_micros,
        @brand_id, @campaign_id, @variant_id, @shot_id, @requested_by)
ON CONFLICT (operation_id) DO NOTHING
RETURNING *;

-- name: InsertCostEntry :exec
INSERT INTO cost_entries (render_job_id, brand_id, campaign_id, variant_id, shot_id, estimated_micros)
VALUES (@render_job_id, @brand_id::bigint, @campaign_id::bigint, @variant_id::bigint, @shot_id::bigint, @estimated_micros);

-- name: CreateCharacterRenderJob :one
-- The Render Job of a Character Study (ADR-0014): owned by a draft Character Version, never a Shot. brand_id is NULL for an
-- Agency-owned Character.
INSERT INTO render_jobs (operation_id, step, provider, status, input, input_checksum, live, estimated_cost_micros,
                         max_cost_micros, brand_id, character_version_id, requested_by)
VALUES (@operation_id, @step, @provider, 'queued', @input, @input_checksum, false, @estimated_micros, @estimated_micros,
        sqlc.narg('brand_id')::bigint, @character_version_id, @requested_by)
RETURNING id;

-- name: InsertCharacterCostEntry :exec
-- A Character Study's Cost Entry: the Character's Brand, or Agency Overhead (brand_id NULL), and no Campaign, Variant or Shot.
INSERT INTO cost_entries (render_job_id, brand_id, character_version_id, estimated_micros)
VALUES (@render_job_id, sqlc.narg('brand_id')::bigint, @character_version_id, @estimated_micros);

-- name: SetCostEntryActual :exec
-- The actual cost is set once; a later or duplicate completion finds it set and changes nothing.
UPDATE cost_entries SET actual_micros = @actual_micros, cost_source = @cost_source
WHERE render_job_id = @render_job_id AND actual_micros IS NULL;

-- name: GetVersionAttribution :one
SELECT v.variant_id, a.campaign_id, v.locked_by FROM storyboard_versions v
JOIN variants va ON va.id = v.variant_id AND va.brand_id = v.brand_id
JOIN ads a ON a.id = va.ad_id
WHERE v.id = @id AND v.brand_id = @brand_id AND v.locked_at IS NOT NULL;

-- name: ListVersionProductionShots :many
SELECT s.id, s.role, s.framing, s.action, s.audio_mode, s.production_route, s.duration_seconds,
       s.sku_asset_id, s.scene_version_id, a.character_version_id,
       COALESCE((SELECT array_agg(x.reference_file_id ORDER BY x.reference_file_id) FROM shot_source_assets x WHERE x.shot_id = s.id), '{}')::bigint[] AS source_asset_ids
FROM storyboard_shots ss
JOIN shots s ON s.id = ss.shot_id AND s.brand_id = ss.brand_id
JOIN ads a ON a.id = s.ad_id
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id
ORDER BY ss.position;

-- name: GetShotForProduction :one
SELECT s.id, s.role, s.framing, s.action, s.audio_mode, s.production_route, s.duration_seconds,
       s.sku_asset_id, s.scene_version_id, a.character_version_id,
       COALESCE((SELECT array_agg(x.reference_file_id ORDER BY x.reference_file_id) FROM shot_source_assets x WHERE x.shot_id = s.id), '{}')::bigint[] AS source_asset_ids
FROM shots s JOIN ads a ON a.id = s.ad_id
WHERE s.id = @id AND s.brand_id = @brand_id;

-- name: GetShotFirstPassedKeyframe :one
-- The keyframe still of the Shot that passed Take QC first: the one its action job or talking candidates animate. No row
-- while none has passed.
SELECT t.id
FROM takes t
JOIN render_jobs j ON j.id = t.render_job_id
JOIN take_reviews r ON r.take_id = t.id
WHERE j.shot_id = @shot_id AND j.step = 'keyframe' AND r.result = 'PASS'
ORDER BY r.id
LIMIT 1;

-- name: ListVersionRenderJobs :many
-- Every Render Job of the Shots a Storyboard Version lists, with the Take it produced. A Shot shared with another
-- Variant shows the jobs that Variant's lock created.
SELECT j.id, j.shot_id, j.variant_id, j.step, j.status, j.provider, j.estimated_cost_micros, j.actual_cost_micros,
       COALESCE(t.id, 0)::bigint AS take_id, COALESCE(j.failure_code, '')::text AS failure_code
FROM render_jobs j LEFT JOIN takes t ON t.render_job_id = j.id
WHERE j.brand_id = @brand_id
  AND j.shot_id IN (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = @version_id AND brand_id = @brand_id)
ORDER BY j.shot_id, j.id;

-- name: ListVersionTakes :many
SELECT t.id, t.shot_id, t.kind, t.source, COALESCE(t.render_job_id, 0)::bigint AS render_job_id, t.created_at,
       CASE WHEN t.purge_state = 'available' THEN t.poster_uri ELSE '' END::text AS poster_uri, t.purge_state
FROM takes t
WHERE t.brand_id = @brand_id
  AND t.shot_id IN (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = @version_id AND brand_id = @brand_id)
ORDER BY t.shot_id, t.id;

-- name: InsertImportedTake :one
INSERT INTO takes (kind, uri, checksum, duration_ms, size_bytes, brand_id, shot_id, source, license_note, imported_by, poster_uri)
VALUES ('video', @uri, @checksum, @duration_ms, @size_bytes, @brand_id, @shot_id, 'imported', @license_note, @imported_by, @poster_uri)
RETURNING *;

-- name: ShotIsInLockedVersion :one
SELECT EXISTS (
    SELECT 1 FROM storyboard_shots ss JOIN storyboard_versions v ON v.id = ss.storyboard_version_id
    WHERE ss.shot_id = @shot_id AND ss.brand_id = @brand_id AND v.locked_at IS NOT NULL);

-- name: RenderJobAssignmentValid :one
-- Whether the work a Render Job was queued for is still wanted: the Campaign (a Shot's job has one, a Character Study's
-- none) still sits in the Brand, and whoever asked for it is still enabled and still holds one of @roles on the Brand.
SELECT EXISTS (
    SELECT 1 FROM users u
    JOIN brand_assignments ba ON ba.user_id = u.id AND ba.brand_id = @brand_id AND ba.role = ANY(@roles::text[])
    WHERE u.id = @requested_by AND u.disabled_at IS NULL
      AND (sqlc.narg('campaign_id')::bigint IS NULL
           OR EXISTS (SELECT 1 FROM campaigns c WHERE c.id = sqlc.narg('campaign_id')::bigint AND c.brand_id = @brand_id))
) AS valid;

-- name: CancelRenderJob :execrows
-- Ends a job that never reached the Provider: nothing was charged.
UPDATE render_jobs
SET status = 'cancelled', failure_code = @failure_code, failure_message = @failure_message,
    actual_cost_micros = 0, cost_source = 'provider', completed_at = now(), updated_at = now()
WHERE id = @id AND status = 'queued';

-- name: GetShotVoice :one
-- What a Talking Shot's voice job needs: the dialogue, the Campaign's language and the Voice Version that the Character
-- Version's gate recorded, with its ElevenLabs voice ID. A locked Character Version always has one.
SELECT s.dialogue, c.language, k.voice_version_id, vv.provider_voice_id
FROM shots s
JOIN ads a ON a.id = s.ad_id AND a.brand_id = s.brand_id
JOIN campaigns c ON c.id = a.campaign_id AND c.brand_id = a.brand_id
JOIN character_checks k ON k.character_version_id = a.character_version_id AND k.check_key = 'voice_version'
JOIN voice_versions vv ON vv.id = k.voice_version_id
WHERE s.id = @id AND s.brand_id = @brand_id;

-- name: GetAdVoiceVersionVoiceID :one
-- The ElevenLabs voice ID of the Voice Version an ad's Character Version's gate recorded: what its Shots' speech sends.
-- NULL when that Voice Version was saved before voice IDs were asked for.
SELECT vv.provider_voice_id
FROM ads a
JOIN character_checks k ON k.character_version_id = a.character_version_id AND k.check_key = 'voice_version'
JOIN voice_versions vv ON vv.id = k.voice_version_id
WHERE a.id = @ad_id AND a.brand_id = @brand_id;

-- name: GetShotAudioTake :one
-- The locked audio of a Shot: the Take of its succeeded voice job. A Take never changes, so it stays the same audio.
SELECT t.id, t.uri, t.duration_ms, t.checksum
FROM takes t JOIN render_jobs j ON j.id = t.render_job_id
WHERE t.shot_id = @shot_id AND t.brand_id = @brand_id AND t.kind = 'audio' AND j.step = 'voice' AND j.status = 'succeeded'
ORDER BY t.id
LIMIT 1;

-- name: GetTakeAttempt :one
-- What the next attempt after a failed Take is attributed to: the Variant and Campaign of the Render Job that made it, whoever
-- asked for that job, and the newest locked Storyboard Version of that Variant that lists the Shot. No row for a Take no Render
-- Job made (an imported clip): there is nothing to regenerate.
SELECT t.shot_id, j.campaign_id, j.variant_id, j.requested_by,
       COALESCE((SELECT sv.id FROM storyboard_versions sv
        JOIN storyboard_shots ss ON ss.storyboard_version_id = sv.id AND ss.brand_id = sv.brand_id
        WHERE ss.shot_id = t.shot_id AND sv.variant_id = j.variant_id AND sv.brand_id = t.brand_id AND sv.locked_at IS NOT NULL
        ORDER BY sv.version DESC LIMIT 1), 0)::bigint AS version_id
FROM takes t JOIN render_jobs j ON j.id = t.render_job_id
WHERE t.id = @id AND t.brand_id = @brand_id AND t.shot_id IS NOT NULL;

-- name: GetMotionReference :one
-- The motion clip a Motion Transfer takes its movement from: the first video among the source assets its Render Job input
-- names, within the Brand, skipping purged files. No row when none is a video.
SELECT object_key, duration_ms::bigint AS duration_ms FROM reference_files
WHERE id = ANY(@ids::bigint[]) AND brand_id = @brand_id AND kind = 'video' AND purge_state = 'available'
ORDER BY id
LIMIT 1;

-- name: GetShotPromptFacts :one
-- What the Prompt Templates of a Shot's jobs are filled from besides the Shot itself: its Character Version's subject
-- and pronouns, its Product State and its SKU's name.
SELECT cv.subject, cv.pronouns, s.product_state, COALESCE(k.name, '')::text AS sku_name
FROM shots s
JOIN ads a ON a.id = s.ad_id
JOIN character_versions cv ON cv.id = a.character_version_id
LEFT JOIN skus k ON k.id = s.sku_id
WHERE s.id = @id AND s.brand_id = @brand_id;

-- name: ListShotReferences :many
-- The reference files a Shot's jobs send, with their checksums, for the render log: the Character Version's portrait
-- and angles, the Scene version, the SKU asset and the Motion Transfer source assets, with the Storage keys a live
-- Provider reads them from.
SELECT 'character_image'::text AS kind, ci.id, ci.sha256, ci.object_key
FROM shots s JOIN ads a ON a.id = s.ad_id JOIN character_images ci ON ci.character_version_id = a.character_version_id
WHERE s.id = @id AND s.brand_id = @brand_id AND ci.purge_state = 'available'
UNION ALL
SELECT 'scene_version', sv.id, sv.sha256, sv.object_key FROM shots s JOIN scene_versions sv ON sv.id = s.scene_version_id
WHERE s.id = @id AND s.brand_id = @brand_id
UNION ALL
SELECT 'sku_asset', r.id, r.sha256, r.object_key FROM shots s JOIN reference_files r ON r.id = s.sku_asset_id
WHERE s.id = @id AND s.brand_id = @brand_id
UNION ALL
SELECT 'source_asset', r.id, r.sha256, r.object_key FROM shot_source_assets x JOIN reference_files r ON r.id = x.reference_file_id
WHERE x.shot_id = @id AND x.brand_id = @brand_id
ORDER BY kind, id;
