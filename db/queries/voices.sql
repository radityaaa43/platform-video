-- A Voice belongs to one Brand, or to the Agency when brand_id is NULL. Every query names its owner: the
-- sqlc.narg brand_id is NULL for the Agency, so no query reads across owners.

-- name: CreateVoice :one
INSERT INTO voices (brand_id, name, created_by) VALUES (sqlc.narg('brand_id')::bigint, @name, @created_by)
ON CONFLICT (coalesce(brand_id, 0), lower(btrim(name))) DO NOTHING
RETURNING id, created_at;

-- name: LockVoice :one
-- Serializes new versions of one Voice, so version numbers are assigned one at a time.
SELECT id FROM voices
WHERE id = @id AND (brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND brand_id IS NULL))
FOR UPDATE;

-- name: InsertVoiceVersion :one
INSERT INTO voice_versions (brand_id, voice_id, version, language, object_key, original_filename, content_type, size_bytes, sha256, created_by,
                            provider, provider_voice_id)
VALUES (sqlc.narg('brand_id')::bigint, @voice_id, (SELECT COALESCE(max(version), 0) + 1 FROM voice_versions WHERE voice_id = @voice_id),
        @language, @object_key, @original_filename, @content_type, @size_bytes, @sha256, @created_by, @provider::text, @provider_voice_id::text)
RETURNING id, version;

-- name: ListOwnerVoices :many
-- Every Voice of the owner with all its versions: Voices by name, versions newest first. A Voice with no version
-- yet still appears, with a NULL version.
SELECT v.id AS voice_id, v.name, v.created_at AS voice_created_at, vv.id AS version_id, vv.version, vv.language, vv.original_filename,
       vv.content_type, vv.size_bytes, vv.sha256, u.email AS created_by, vv.created_at, COALESCE(vv.purge_state, 'available')::text AS purge_state,
       vv.provider, vv.provider_voice_id
FROM voices v
LEFT JOIN voice_versions vv ON vv.voice_id = v.id
LEFT JOIN users u ON u.id = vv.created_by
WHERE v.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND v.brand_id IS NULL)
ORDER BY lower(v.name), v.id, vv.version DESC;

-- name: GetVoiceVersionAudio :one
SELECT vv.object_key, vv.content_type, vv.size_bytes, vv.purge_state
FROM voice_versions vv
WHERE vv.voice_id = @voice_id AND vv.version = @version
  AND (vv.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND vv.brand_id IS NULL));

-- name: GetVoiceVersionOwner :one
SELECT id, brand_id, language, provider_voice_id, purge_state FROM voice_versions WHERE id = $1;

-- name: GetVoiceVersion :one
SELECT vv.id, vv.version, vv.language, vv.original_filename, vv.content_type, vv.size_bytes, vv.sha256, u.email AS created_by, vv.created_at,
       vv.provider, vv.provider_voice_id
FROM voice_versions vv
JOIN users u ON u.id = vv.created_by
WHERE vv.id = $1;
