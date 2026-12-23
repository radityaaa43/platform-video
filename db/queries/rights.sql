-- name: InsertClaim :one
INSERT INTO approved_claims (brand_id, created_by) VALUES ($1, $2) RETURNING id;

-- name: LockClaim :one
-- Serialises writers of one Claim, so version numbers are gap-free and a revoked Claim gets no new version.
SELECT id, revoked_at FROM approved_claims WHERE id = $1 AND brand_id = $2 FOR UPDATE;

-- name: NextClaimVersion :one
SELECT (COALESCE(max(version), 0) + 1)::int FROM approved_claim_versions WHERE claim_id = $1 AND brand_id = $2;

-- name: InsertClaimVersion :one
INSERT INTO approved_claim_versions (brand_id, claim_id, version, text, sources, scope_kind, valid_from, valid_until, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id;

-- name: InsertClaimScopeProducts :exec
INSERT INTO approved_claim_scope_items (version_id, brand_id, product_id)
SELECT @version_id::bigint, @brand_id::bigint, p FROM unnest(@product_ids::bigint[]) AS p;

-- name: InsertClaimScopeSKUs :exec
INSERT INTO approved_claim_scope_items (version_id, brand_id, sku_id)
SELECT @version_id::bigint, @brand_id::bigint, k FROM unnest(@sku_ids::bigint[]) AS k;

-- name: CountBrandProducts :one
SELECT count(*) FROM products WHERE brand_id = @brand_id AND id = ANY(@ids::bigint[]);

-- name: CountBrandSKUs :one
SELECT count(*) FROM skus WHERE brand_id = @brand_id AND id = ANY(@ids::bigint[]);

-- name: ListClaimVersions :many
-- Every version of the Brand's Claims (or of one Claim), newest Claim first and newest version first within it.
SELECT c.id AS claim_id, c.revoked_at, v.version, v.text, v.sources, v.scope_kind, v.valid_from, v.valid_until, v.created_at,
       COALESCE(array_agg(i.product_id ORDER BY i.product_id) FILTER (WHERE i.product_id IS NOT NULL), '{}')::bigint[] AS product_ids,
       COALESCE(array_agg(i.sku_id ORDER BY i.sku_id) FILTER (WHERE i.sku_id IS NOT NULL), '{}')::bigint[] AS sku_ids
FROM approved_claims c
JOIN approved_claim_versions v ON v.claim_id = c.id AND v.brand_id = c.brand_id
LEFT JOIN approved_claim_scope_items i ON i.version_id = v.id
WHERE c.brand_id = @brand_id AND (sqlc.narg('claim_id')::bigint IS NULL OR c.id = sqlc.narg('claim_id')::bigint)
GROUP BY c.id, v.id
ORDER BY c.id DESC, v.version DESC;

-- name: RevokeClaim :exec
UPDATE approved_claims SET revoked_at = $3, revoked_by = $4 WHERE id = $1 AND brand_id = $2;

-- name: InsertUsageGrant :one
INSERT INTO usage_grants (brand_id, asset_kind, asset_id, scope, valid_from, valid_until, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: ListGrantableAssets :many
-- What a Usage Grant may cover: the Agency's own Characters and Voices, Characters first, each by name. Listing the
-- choices and checking a new grant both read it, so they cannot disagree; the kind and id narrow it to one asset.
-- version and image_id locate the preview (the newest master portrait, or the newest preview audio); 0 means none.
SELECT a.asset_kind::text AS asset_kind, a.id::bigint AS id, a.name::text AS name, a.version::int AS version, a.image_id::bigint AS image_id
FROM (
    SELECT 'character' AS asset_kind, c.id, c.name, coalesce(p.version, 0) AS version, coalesce(p.image_id, 0) AS image_id
    FROM characters c
    LEFT JOIN LATERAL (
        SELECT v.version, i.id AS image_id
        FROM character_versions v
        JOIN character_images i ON i.character_version_id = v.id AND i.kind = 'master' AND i.purge_state = 'available'
        WHERE v.character_id = c.id
        ORDER BY v.version DESC LIMIT 1) p ON true
    WHERE c.brand_id IS NULL
    UNION ALL
    SELECT 'voice', o.id, o.name, coalesce(p.version, 0), 0
    FROM voices o
    LEFT JOIN LATERAL (
        SELECT v.version FROM voice_versions v
        WHERE v.voice_id = o.id AND v.purge_state = 'available'
        ORDER BY v.version DESC LIMIT 1) p ON true
    WHERE o.brand_id IS NULL
) a
WHERE (sqlc.narg('asset_kind')::text IS NULL OR a.asset_kind = sqlc.narg('asset_kind')::text)
  AND (sqlc.narg('asset_id')::bigint IS NULL OR a.id = sqlc.narg('asset_id')::bigint)
ORDER BY a.asset_kind, lower(a.name), a.id;

-- name: ListUsageGrants :many
-- asset_name is '' when the asset is missing, or owned by another Brand: a grant may cite any id, so a name is only read from an Agency-owned asset or the grant's own Brand.
SELECT g.id, g.brand_id, g.asset_kind, g.asset_id, g.scope, g.valid_from, g.valid_until, g.created_at, g.revoked_at,
       coalesce(c.name, v.name, '')::text AS asset_name
FROM usage_grants g
LEFT JOIN characters c ON g.asset_kind = 'character' AND c.id = g.asset_id AND coalesce(c.brand_id, g.brand_id) = g.brand_id
LEFT JOIN voices v ON g.asset_kind = 'voice' AND v.id = g.asset_id AND coalesce(v.brand_id, g.brand_id) = g.brand_id
WHERE g.brand_id = @brand_id
  AND (sqlc.narg('grant_id')::bigint IS NULL OR g.id = sqlc.narg('grant_id')::bigint)
ORDER BY g.id DESC;

-- name: LockUsageGrant :one
SELECT id, revoked_at FROM usage_grants WHERE id = $1 AND brand_id = $2 FOR UPDATE;

-- name: RevokeUsageGrant :exec
UPDATE usage_grants SET revoked_at = $3, revoked_by = $4 WHERE id = $1 AND brand_id = $2;
