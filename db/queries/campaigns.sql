-- name: ListUsableCharacterVersions :many
-- The Character Versions @brand_id may pin: its own, and an Agency-owned one covered at @now by a Usage Grant
-- (not revoked, valid_from <= @now < valid_until). One row per version, locked or not; the caller decides.
SELECT v.id, v.character_id, v.version, (v.locked_at IS NOT NULL)::boolean AS locked, c.name, (c.brand_id IS NULL)::boolean AS agency_owned
FROM character_versions v
JOIN characters c ON c.id = v.character_id
WHERE (sqlc.narg('version_id')::bigint IS NULL OR v.id = sqlc.narg('version_id')::bigint)
  AND (v.brand_id = @brand_id::bigint
       OR (v.brand_id IS NULL AND EXISTS (
           SELECT 1 FROM usage_grants g
           WHERE g.brand_id = @brand_id::bigint AND g.asset_kind = 'character' AND g.asset_id = v.character_id
             AND g.revoked_at IS NULL AND g.valid_from <= @now::timestamptz AND @now::timestamptz < g.valid_until)))
ORDER BY lower(c.name), c.id, v.version DESC;

-- name: CountBrandSKUIDs :one
SELECT count(*) FROM skus WHERE brand_id = @brand_id AND id = ANY(@ids::bigint[]);

-- name: InsertCampaign :one
INSERT INTO campaigns (brand_id, name, goal, audience, channels, target_duration_seconds, language, tone, cta, deadline,
                       deliverable_target, default_character_version_id, created_by)
VALUES (@brand_id, @name, @goal, @audience, @channels, @target_duration_seconds, @language, @tone, @cta, @deadline,
        @deliverable_target, @default_character_version_id, @created_by)
RETURNING id;

-- name: UpdateCampaign :one
UPDATE campaigns
SET name = @name, goal = @goal, audience = @audience, channels = @channels, target_duration_seconds = @target_duration_seconds,
    language = @language, tone = @tone, cta = @cta, deadline = @deadline, deliverable_target = @deliverable_target,
    default_character_version_id = @default_character_version_id, updated_at = @updated_at
WHERE id = @id AND brand_id = @brand_id
RETURNING id;

-- name: DeleteCampaignSKUs :exec
DELETE FROM campaign_skus WHERE campaign_id = @campaign_id AND brand_id = @brand_id;

-- name: InsertCampaignSKUs :exec
INSERT INTO campaign_skus (campaign_id, brand_id, sku_id)
SELECT @campaign_id::bigint, @brand_id::bigint, k FROM unnest(@sku_ids::bigint[]) AS k;

-- name: ListCampaigns :many
-- The Brand's Campaigns, newest first, or just one when @campaign_id is given.
-- shortcut: no paging; page the list when a Brand holds more than a few hundred Campaigns.
SELECT c.id, c.name, c.goal, c.audience, c.channels, c.target_duration_seconds, c.language, c.tone, c.cta, c.deadline,
       c.deliverable_target, c.default_character_version_id, c.created_at, c.updated_at,
       ch.id AS character_id, ch.name AS character_name, v.version AS character_version,
       (ch.brand_id IS NULL)::boolean AS character_agency_owned,
       -- A Deliverable is a Variant with an approved package, counted once (the deliverable_variants view).
       (SELECT count(*) FROM deliverable_variants dv WHERE dv.campaign_id = c.id AND dv.brand_id = c.brand_id)::int AS deliverables_delivered
FROM campaigns c
JOIN character_versions v ON v.id = c.default_character_version_id
JOIN characters ch ON ch.id = v.character_id
WHERE c.brand_id = @brand_id AND (sqlc.narg('campaign_id')::bigint IS NULL OR c.id = sqlc.narg('campaign_id')::bigint)
ORDER BY c.id DESC;

-- name: ListCampaignSKUs :many
SELECT cs.campaign_id, k.id, k.name, p.name AS product_name
FROM campaign_skus cs
JOIN skus k ON k.id = cs.sku_id
JOIN products p ON p.id = k.product_id
WHERE cs.brand_id = @brand_id
ORDER BY cs.campaign_id, lower(k.name), k.id;
