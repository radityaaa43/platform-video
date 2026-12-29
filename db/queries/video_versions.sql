-- name: ListCompleteVersions :many
-- Those of @version_ids that are locked and have a Selected Take for every Shot they list: the ones ready to assemble.
SELECT v.id
FROM storyboard_versions v
WHERE v.id = ANY(@version_ids::bigint[]) AND v.brand_id = @brand_id AND v.locked_at IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM storyboard_shots ss
      LEFT JOIN selected_takes st ON st.storyboard_version_id = ss.storyboard_version_id AND st.shot_id = ss.shot_id
      WHERE ss.storyboard_version_id = v.id AND st.shot_id IS NULL)
ORDER BY v.id;

-- name: ListVersionAssemblyShots :many
-- What assembly needs of each Shot of a Storyboard Version, in order: its Selected Take (0 when it has none yet) and its
-- locked audio Take (0 when it has none). speech_owed: the Shot has a voice job but no audio Take yet; speech_failed: and
-- its latest voice job ended without one, so only a retry brings it; speech_unresolved: an operator has to reconcile it.
SELECT ss.position, s.id AS shot_id, s.role, s.dialogue, s.audio_mode, s.duration_seconds,
       COALESCE(st.take_id, 0)::bigint AS take_id, COALESCE(t.uri, '')::text AS uri, COALESCE(t.checksum, '')::text AS checksum,
       COALESCE(au.id, 0)::bigint AS audio_take_id, COALESCE(au.uri, '')::text AS audio_uri, COALESCE(au.checksum, '')::text AS audio_checksum,
       (au.id IS NULL AND vo.status IS NOT NULL)::boolean AS speech_owed,
       (au.id IS NULL AND COALESCE(vo.status, '') IN ('failed', 'cancelled'))::boolean AS speech_failed,
       (au.id IS NULL AND COALESCE(vo.status, '') = 'needs_reconciliation')::boolean AS speech_unresolved
FROM storyboard_shots ss
JOIN shots s ON s.id = ss.shot_id AND s.brand_id = ss.brand_id
LEFT JOIN selected_takes st ON st.storyboard_version_id = ss.storyboard_version_id AND st.shot_id = s.id
LEFT JOIN takes t ON t.id = st.take_id
LEFT JOIN LATERAL (
    SELECT a.id, a.uri, a.checksum FROM takes a JOIN render_jobs j ON j.id = a.render_job_id
    WHERE a.shot_id = s.id AND a.brand_id = s.brand_id AND a.kind = 'audio' AND j.step = 'voice' AND j.status = 'succeeded'
    ORDER BY a.id LIMIT 1
) au ON true
LEFT JOIN LATERAL (
    SELECT j.status FROM render_jobs j WHERE j.shot_id = s.id AND j.brand_id = s.brand_id AND j.step = 'voice' ORDER BY j.id DESC LIMIT 1
) vo ON true
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id
ORDER BY ss.position;

-- name: ListLockedVersionIDsOfShot :many
-- The locked Storyboard Versions listing a Shot: the ones its arriving speech may complete.
SELECT v.id FROM storyboard_versions v
JOIN storyboard_shots ss ON ss.storyboard_version_id = v.id AND ss.shot_id = @shot_id
WHERE v.brand_id = @brand_id AND v.locked_at IS NOT NULL ORDER BY v.id;

-- name: LockVersionForAssembly :one
-- Serializes the assemblies of one locked Storyboard Version, so two jobs never take the same version number.
SELECT id FROM storyboard_versions WHERE id = @id AND brand_id = @brand_id AND locked_at IS NOT NULL FOR UPDATE;

-- name: GetLatestVideoSelection :one
-- An External Finish makes no selection, so only assembled versions say which Selected Takes were last assembled.
SELECT version, selection_key FROM video_versions WHERE storyboard_version_id = @version_id AND brand_id = @brand_id AND origin = 'assembled' ORDER BY version DESC LIMIT 1;

-- name: InsertVideoVersion :one
INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest, poster_uri, srt_uri)
SELECT @brand_id, @version_id, COALESCE(max(version), 0) + 1, @selection_key, @uri, @subtitles_uri, @checksum, @size_bytes, @duration_ms, @manifest, @poster_uri, @srt_uri
FROM video_versions WHERE storyboard_version_id = @version_id
RETURNING id, version, created_at;

-- name: ListVideoVersions :many
SELECT v.id, v.version, v.origin, v.selection_key, v.checksum, v.size_bytes, v.duration_ms, v.manifest, v.created_at, v.poster_uri, v.srt_uri,
       v.purge_state, v.purged_at, COALESCE(u.email, '')::text AS purged_by,
       (SELECT min(i.published_at) FROM publication_intents i JOIN publication_packages p ON p.id = i.package_id AND p.brand_id = i.brand_id
        WHERE p.video_version_id = v.id AND p.brand_id = v.brand_id AND i.status = 'published')::timestamptz AS first_live_at,
       -- the aspects an unreviewed version waits on a QC Reviewer for, because Automated QC could not verify them
       COALESCE((SELECT h.aspects FROM automated_qc_holds h WHERE h.video_version_id = v.id
                 AND NOT EXISTS (SELECT 1 FROM video_version_reviews r WHERE r.video_version_id = v.id)), '{}')::text[] AS qc_held
FROM video_versions v LEFT JOIN users u ON u.id = v.purged_by
WHERE v.storyboard_version_id = @version_id AND v.brand_id = @brand_id ORDER BY v.version DESC;

-- name: GetVideoVersion :one
SELECT id, uri, subtitles_uri, poster_uri, srt_uri, checksum, version, size_bytes, origin, duration_ms FROM video_versions WHERE id = @id AND brand_id = @brand_id;

-- name: UpsertAssemblyFailure :exec
INSERT INTO video_assembly_failures (storyboard_version_id, brand_id, selection_key, code, take_id)
VALUES (@version_id, @brand_id, @selection_key, @code, sqlc.narg(take_id))
ON CONFLICT (storyboard_version_id) DO UPDATE
SET selection_key = EXCLUDED.selection_key, code = EXCLUDED.code, take_id = EXCLUDED.take_id, failed_at = now();

-- name: GetAssemblyFailure :one
SELECT selection_key, code, take_id FROM video_assembly_failures WHERE storyboard_version_id = @version_id AND brand_id = @brand_id;

-- name: DeleteAssemblyFailure :execrows
DELETE FROM video_assembly_failures WHERE storyboard_version_id = @version_id AND brand_id = @brand_id;

-- name: GetVersionLock :one
-- Whether a Storyboard Version of the Brand exists, and whether it is locked (an External Finish needs it locked).
SELECT (locked_at IS NOT NULL)::boolean AS locked FROM storyboard_versions WHERE id = @id AND brand_id = @brand_id;

-- name: ListVersionSKUIDs :many
-- The SKUs the Shots of a Storyboard Version are about: the ones a declared Approved Claim has to cover.
SELECT DISTINCT s.sku_id FROM storyboard_shots ss
JOIN shots s ON s.id = ss.shot_id AND s.brand_id = ss.brand_id
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id AND s.sku_id IS NOT NULL;

-- name: InsertExternalFinish :one
-- Numbered with the assembled versions of the Storyboard Version; the caller holds LockVersionForAssembly.
INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest, origin, created_by, poster_uri)
SELECT @brand_id, @version_id, COALESCE(max(version), 0) + 1, '', @uri, '', @checksum, @size_bytes, @duration_ms, @manifest, 'external', @created_by, @poster_uri
FROM video_versions WHERE storyboard_version_id = @version_id
RETURNING id, version, created_at;

-- name: GetVersionBriefCTA :one
-- The brief's CTA, which assembly burns onto the Shot whose role is CTA.
SELECT c.cta FROM storyboard_versions sv
JOIN variants v ON v.id = sv.variant_id AND v.brand_id = sv.brand_id
JOIN ads a ON a.id = v.ad_id AND a.brand_id = v.brand_id
JOIN campaigns c ON c.id = a.campaign_id AND c.brand_id = a.brand_id
WHERE sv.id = @version_id AND sv.brand_id = @brand_id;
