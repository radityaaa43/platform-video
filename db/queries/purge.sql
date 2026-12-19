-- name: GetVideoVersionPurge :one
-- A Video Version and where its Purge stands, for the preview.
SELECT id, version, purge_state FROM video_versions WHERE id = @id AND brand_id = @brand_id;

-- name: LockVideoVersionPurge :one
-- The same, locked: two Purges of one Video Version run one after the other.
SELECT id, version, purge_state FROM video_versions WHERE id = @id AND brand_id = @brand_id FOR UPDATE;

-- name: ListUnsentIntentsOfVideoVersions :many
-- The Publication Intents of the Video Versions' packages that have not gone to the channel: scheduled, or an upload-ready package.
SELECT i.id
FROM publication_intents i
JOIN publication_packages p ON p.id = i.package_id AND p.brand_id = i.brand_id
WHERE i.brand_id = @brand_id AND p.video_version_id = ANY(@video_version_ids::bigint[]) AND i.status IN ('scheduled', 'upload_ready')
ORDER BY i.id
FOR UPDATE OF i;
