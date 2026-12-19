-- name: LockSKU :one
-- Serializes imports into one SKU, so version numbers are assigned one at a time.
SELECT id FROM skus WHERE id = $1 AND brand_id = $2 FOR UPDATE;

-- name: InsertReferenceFile :one
INSERT INTO reference_files (brand_id, sku_id, version, kind, object_key, original_filename, content_type, size_bytes, sha256, width, height, duration_ms, imported_by)
VALUES (@brand_id, @sku_id, (SELECT COALESCE(max(version), 0) + 1 FROM reference_files WHERE sku_id = @sku_id),
        @kind, @object_key, @original_filename, @content_type, @size_bytes, @sha256, @width, @height, @duration_ms, @imported_by)
RETURNING id, version;

-- name: ListSKUReferenceFiles :many
SELECT r.id, r.version, r.kind, r.object_key, r.original_filename, r.content_type, r.size_bytes, r.sha256,
       r.width, r.height, r.duration_ms, u.email AS imported_by, r.imported_at, r.purge_state
FROM reference_files r
JOIN users u ON u.id = r.imported_by
WHERE r.sku_id = $1 AND r.brand_id = $2
ORDER BY r.version DESC;

-- name: GetReferenceFile :one
SELECT r.id, r.version, r.kind, r.object_key, r.original_filename, r.content_type, r.size_bytes, r.sha256,
       r.width, r.height, r.duration_ms, u.email AS imported_by, r.imported_at, r.purge_state
FROM reference_files r
JOIN users u ON u.id = r.imported_by
WHERE r.sku_id = $1 AND r.brand_id = $2 AND r.version = $3;
