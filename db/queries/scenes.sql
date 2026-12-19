-- name: CreateScene :one
INSERT INTO scenes (brand_id, name) VALUES ($1, $2)
ON CONFLICT (brand_id, lower(btrim(name))) DO NOTHING
RETURNING id, created_at;

-- name: GetScene :one
SELECT id FROM scenes WHERE id = $1 AND brand_id = $2;

-- name: LockScene :one
-- Serializes new versions of one Scene, so version numbers are assigned one at a time.
SELECT id FROM scenes WHERE id = $1 AND brand_id = $2 FOR UPDATE;

-- name: InsertSceneVersion :one
INSERT INTO scene_versions (brand_id, scene_id, version, object_key, original_filename, content_type, size_bytes, sha256, width, height, created_by)
VALUES (@brand_id, @scene_id, (SELECT COALESCE(max(version), 0) + 1 FROM scene_versions WHERE scene_id = @scene_id),
        @object_key, @original_filename, @content_type, @size_bytes, @sha256, @width, @height, @created_by)
RETURNING id, version;

-- name: ListBrandSceneVersions :many
-- Every version of every Scene in the Brand: Scenes by name, versions newest first.
SELECT s.id AS scene_id, s.name, s.created_at AS scene_created_at, v.version, v.object_key, v.original_filename, v.content_type,
       v.size_bytes, v.sha256, v.width, v.height, u.email AS created_by, v.created_at, v.purge_state
FROM scenes s
JOIN scene_versions v ON v.scene_id = s.id AND v.brand_id = s.brand_id
JOIN users u ON u.id = v.created_by
WHERE s.brand_id = $1
ORDER BY lower(s.name), s.id, v.version DESC;

-- name: GetSceneVersion :one
SELECT v.version, v.object_key, v.original_filename, v.content_type, v.size_bytes, v.sha256,
       v.width, v.height, u.email AS created_by, v.created_at, v.purge_state
FROM scene_versions v
JOIN users u ON u.id = v.created_by
WHERE v.scene_id = $1 AND v.brand_id = $2 AND v.version = $3;
