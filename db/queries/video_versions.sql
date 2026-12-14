-- name: ListCompleteVersionsForShot :many
-- The locked Storyboard Versions that list a Shot and whose every Shot has a Selected Take: the ones ready to assemble.
SELECT v.id
FROM storyboard_versions v
JOIN storyboard_shots own ON own.storyboard_version_id = v.id AND own.shot_id = @shot_id
WHERE v.brand_id = @brand_id AND v.locked_at IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM storyboard_shots ss
      LEFT JOIN selected_takes st ON st.shot_id = ss.shot_id
      WHERE ss.storyboard_version_id = v.id AND st.shot_id IS NULL)
ORDER BY v.id;

-- name: ListVersionAssemblyShots :many
-- What assembly needs of each Shot of a Storyboard Version, in order: its Selected Take (0 when it has none yet) and its
-- locked audio Take (0 when it has none: a silent Shot, or Real Footage).
SELECT ss.position, s.id AS shot_id, s.role, s.dialogue, s.audio_mode, s.duration_seconds,
       COALESCE(st.take_id, 0)::bigint AS take_id, COALESCE(t.uri, '')::text AS uri, COALESCE(t.checksum, '')::text AS checksum,
       COALESCE(au.id, 0)::bigint AS audio_take_id, COALESCE(au.uri, '')::text AS audio_uri, COALESCE(au.checksum, '')::text AS audio_checksum
FROM storyboard_shots ss
JOIN shots s ON s.id = ss.shot_id AND s.brand_id = ss.brand_id
LEFT JOIN selected_takes st ON st.shot_id = s.id
LEFT JOIN takes t ON t.id = st.take_id
LEFT JOIN LATERAL (
    SELECT a.id, a.uri, a.checksum FROM takes a JOIN render_jobs j ON j.id = a.render_job_id
    WHERE a.shot_id = s.id AND a.brand_id = s.brand_id AND a.kind = 'audio' AND j.step = 'voice' AND j.status = 'succeeded'
    ORDER BY a.id LIMIT 1
) au ON true
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id
ORDER BY ss.position;

-- name: LockVersionForAssembly :one
-- Serializes the assemblies of one locked Storyboard Version, so two jobs never take the same version number.
SELECT id FROM storyboard_versions WHERE id = @id AND brand_id = @brand_id AND locked_at IS NOT NULL FOR UPDATE;

-- name: GetLatestVideoSelection :one
SELECT version, selection_key FROM video_versions WHERE storyboard_version_id = @version_id AND brand_id = @brand_id ORDER BY version DESC LIMIT 1;

-- name: InsertVideoVersion :one
INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest)
SELECT @brand_id, @version_id, COALESCE(max(version), 0) + 1, @selection_key, @uri, @subtitles_uri, @checksum, @size_bytes, @duration_ms, @manifest
FROM video_versions WHERE storyboard_version_id = @version_id
RETURNING id, version, created_at;

-- name: ListVideoVersions :many
SELECT id, version, selection_key, checksum, size_bytes, duration_ms, manifest, created_at
FROM video_versions WHERE storyboard_version_id = @version_id AND brand_id = @brand_id ORDER BY version DESC;

-- name: GetVideoVersion :one
SELECT id, uri, subtitles_uri, checksum, version, size_bytes FROM video_versions WHERE id = @id AND brand_id = @brand_id;

-- name: UpsertAssemblyFailure :exec
INSERT INTO video_assembly_failures (storyboard_version_id, brand_id, selection_key, code, take_id)
VALUES (@version_id, @brand_id, @selection_key, @code, sqlc.narg(take_id))
ON CONFLICT (storyboard_version_id) DO UPDATE
SET selection_key = EXCLUDED.selection_key, code = EXCLUDED.code, take_id = EXCLUDED.take_id, failed_at = now();

-- name: GetAssemblyFailure :one
SELECT selection_key, code, take_id FROM video_assembly_failures WHERE storyboard_version_id = @version_id AND brand_id = @brand_id;

-- name: DeleteAssemblyFailure :execrows
DELETE FROM video_assembly_failures WHERE storyboard_version_id = @version_id AND brand_id = @brand_id;
