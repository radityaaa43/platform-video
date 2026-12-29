-- name: GetStoryboardCampaign :one
SELECT id, name, target_duration_seconds, default_character_version_id
FROM campaigns WHERE id = @id AND brand_id = @brand_id;

-- name: InsertAd :one
INSERT INTO ads (brand_id, campaign_id, core_message, character_version_id, created_by)
VALUES (@brand_id, @campaign_id, @core_message, @character_version_id, @created_by)
RETURNING id;

-- name: InsertAdSKUsFromCampaign :exec
INSERT INTO ad_skus (ad_id, brand_id, sku_id)
SELECT @ad_id::bigint, c.brand_id, c.sku_id FROM campaign_skus c WHERE c.campaign_id = @campaign_id AND c.brand_id = @brand_id;

-- name: GetAdDefaultSKU :one
-- The Ad's first SKU by name and its newest reference image (0 when it has only videos): what a new Shot starts with.
SELECT k.id AS sku_id, COALESCE((SELECT r.id FROM reference_files r WHERE r.sku_id = k.id AND r.kind = 'image' AND r.purge_state = 'available' ORDER BY r.version DESC LIMIT 1), 0)::bigint AS asset_id
FROM ad_skus a JOIN skus k ON k.id = a.sku_id
WHERE a.ad_id = @ad_id AND a.brand_id = @brand_id
ORDER BY lower(k.name), k.id LIMIT 1;

-- name: InsertVariant :one
INSERT INTO variants (brand_id, ad_id, position) VALUES (@brand_id, @ad_id, @position) RETURNING id;

-- name: InsertShot :one
INSERT INTO shots (brand_id, ad_id, variant_id, role, duration_seconds, framing, action, dialogue, audio_mode, production_route, sku_id, sku_asset_id, scene_version_id)
VALUES (@brand_id, @ad_id, sqlc.narg('variant_id'), @role, @duration_seconds, @framing, @action, @dialogue, @audio_mode, @production_route, sqlc.narg('sku_id'), sqlc.narg('sku_asset_id'), sqlc.narg('scene_version_id'))
RETURNING id;

-- name: InsertStoryboardVersion :one
INSERT INTO storyboard_versions (brand_id, variant_id, version, created_by, drafted_by_ai) VALUES (@brand_id, @variant_id, 1, @created_by, @drafted_by_ai) RETURNING id;

-- name: InsertStoryboardShot :exec
INSERT INTO storyboard_shots (storyboard_version_id, brand_id, shot_id, position) VALUES (@storyboard_version_id, @brand_id, @shot_id, @position);

-- name: GetAd :one
SELECT a.id, a.campaign_id, a.core_message, a.character_version_id, a.created_at,
       c.name AS campaign_name, c.target_duration_seconds,
       ch.id AS character_id, ch.name AS character_name, v.version AS character_version,
       (ch.brand_id IS NULL)::boolean AS character_agency_owned
FROM ads a
JOIN campaigns c ON c.id = a.campaign_id
JOIN character_versions v ON v.id = a.character_version_id
JOIN characters ch ON ch.id = v.character_id
WHERE a.id = @id AND a.brand_id = @brand_id AND a.campaign_id = @campaign_id;

-- name: ListCampaignAds :many
SELECT id, core_message, created_at FROM ads WHERE campaign_id = @campaign_id AND brand_id = @brand_id ORDER BY id DESC;

-- name: ListAdSKUs :many
SELECT a.ad_id, k.id, k.name, p.name AS product_name
FROM ad_skus a JOIN skus k ON k.id = a.sku_id JOIN products p ON p.id = k.product_id
WHERE a.brand_id = @brand_id AND a.ad_id = ANY(@ad_ids::bigint[])
ORDER BY a.ad_id, lower(k.name), k.id;

-- name: ListAdVariants :many
-- Each Variant of the given Ads with its latest Storyboard Version, the timeline total of that version, whether it is
-- locked and whether a Video Version was assembled from it.
SELECT v.id, v.ad_id, v.position, sv.id AS storyboard_version_id, sv.version,
       COALESCE(sum(s.duration_seconds), 0)::int AS total_seconds, count(s.id)::int AS shot_count,
       (sv.locked_at IS NOT NULL)::boolean AS locked,
       EXISTS (SELECT 1 FROM video_versions vv WHERE vv.storyboard_version_id = sv.id) AS has_video
FROM variants v
JOIN storyboard_versions sv ON sv.variant_id = v.id AND sv.brand_id = v.brand_id
             AND sv.version = (SELECT max(x.version) FROM storyboard_versions x WHERE x.variant_id = v.id)
LEFT JOIN storyboard_shots ss ON ss.storyboard_version_id = sv.id
LEFT JOIN shots s ON s.id = ss.shot_id
WHERE v.brand_id = @brand_id AND v.ad_id = ANY(@ad_ids::bigint[])
GROUP BY v.id, sv.id
ORDER BY v.ad_id, v.position;

-- name: ListAdVariantVideos :many
-- The newest Video Version of each given Variant's latest Storyboard Version, and how far it has come: its Final Video QC
-- result, the approval state of its packages and whether one is scheduled or published. approval and publication are ''
-- until a package version is submitted (or an intent exists); a package whose newest version is a draft is left out.
-- approval is the worst state across its packages: revision_requested, pending, approved, not_required.
SELECT var.id AS variant_id, vv.id, vv.version, (vv.poster_uri <> '' AND vv.purge_state = 'available')::boolean AS has_poster,
       COALESCE(r.result, '')::text AS qc,
       COALESCE(pk.approval, '')::text AS approval, COALESCE(pk.publication, '')::text AS publication
FROM variants var
JOIN storyboard_versions sv ON sv.variant_id = var.id AND sv.brand_id = var.brand_id
             AND sv.version = (SELECT max(x.version) FROM storyboard_versions x WHERE x.variant_id = var.id)
JOIN LATERAL (
    SELECT n.id, n.version, n.poster_uri, n.purge_state FROM video_versions n
    WHERE n.storyboard_version_id = sv.id AND n.brand_id = sv.brand_id ORDER BY n.version DESC LIMIT 1
) vv ON true
LEFT JOIN video_version_reviews r ON r.video_version_id = vv.id AND r.brand_id = var.brand_id
LEFT JOIN LATERAL (
    SELECT CASE WHEN bool_or(s.state = 'revision_requested') THEN 'revision_requested'
                WHEN bool_or(s.state = 'pending') THEN 'pending'
                WHEN bool_or(s.state = 'approved') THEN 'approved'
                WHEN count(*) > 0 THEN 'not_required' END AS approval,
           CASE WHEN bool_or(s.published) THEN 'published' WHEN bool_or(s.scheduled) THEN 'scheduled' END AS publication
    FROM (
        SELECT CASE WHEN NOT COALESCE(m.approval_and_qc_required, false) THEN 'not_required'
                    WHEN EXISTS (SELECT 1 FROM package_approvals a WHERE a.package_version_id = pv.id AND a.brand_id = pv.brand_id AND a.decision = 'revision_requested') THEN 'revision_requested'
                    WHEN EXISTS (SELECT 1 FROM package_approvals a WHERE a.package_version_id = pv.id AND a.brand_id = pv.brand_id AND a.completes) THEN 'approved'
                    ELSE 'pending' END AS state,
               EXISTS (SELECT 1 FROM publication_intents i WHERE i.package_version_id = pv.id AND i.brand_id = pv.brand_id AND i.status = 'published') AS published,
               EXISTS (SELECT 1 FROM publication_intents i WHERE i.package_version_id = pv.id AND i.brand_id = pv.brand_id AND i.status IN ('scheduled', 'sent', 'uncertain')) AS scheduled
        FROM publication_packages p
        JOIN LATERAL (
            SELECT y.id, y.brand_id, y.status, y.mandate_id FROM publication_package_versions y
            WHERE y.package_id = p.id AND y.brand_id = p.brand_id ORDER BY y.version DESC LIMIT 1
        ) pv ON pv.status = 'submitted'
        LEFT JOIN brand_mandate_versions m ON m.id = pv.mandate_id AND m.brand_id = p.brand_id
        WHERE p.video_version_id = vv.id AND p.brand_id = var.brand_id
    ) s
) pk ON true
WHERE var.brand_id = @brand_id AND var.ad_id = ANY(@ad_ids::bigint[]);

-- name: GetStoryboardVersion :one
SELECT sv.id, sv.version, sv.order_version, sv.drafted_by_ai, sv.variant_id, v.position AS variant_position, v.ad_id,
       a.core_message, a.campaign_id, c.name AS campaign_name, c.target_duration_seconds,
       sv.locked_at, lu.email AS locked_by
FROM storyboard_versions sv
JOIN variants v ON v.id = sv.variant_id
JOIN ads a ON a.id = v.ad_id
JOIN campaigns c ON c.id = a.campaign_id
LEFT JOIN users lu ON lu.id = sv.locked_by
WHERE sv.id = @id AND sv.brand_id = @brand_id;

-- name: LockStoryboardVersion :one
-- Serializes the edits of one draft (reorder, duplicate, remove, lock) so positions never collide; locked_at tells a locked one.
SELECT id, locked_at FROM storyboard_versions WHERE id = @id AND brand_id = @brand_id FOR UPDATE;

-- name: ListStoryboardShots :many
SELECT s.id, s.version, s.ad_id, s.variant_id, s.parent_shot_id, s.role, ss.position, s.duration_seconds, s.framing, s.action, s.dialogue,
       s.audio_mode, s.production_route, s.route_chosen, s.product_state,
       s.sku_id, k.name AS sku_name, p.name AS product_name,
       s.sku_asset_id, r.version AS sku_asset_version, r.kind AS sku_asset_kind,
       s.scene_version_id, sv.version AS scene_version, sc.id AS scene_id, sc.name AS scene_name,
       (SELECT count(*) FROM storyboard_shots x WHERE x.shot_id = s.id)::int AS used_by
FROM storyboard_shots ss
JOIN shots s ON s.id = ss.shot_id
LEFT JOIN skus k ON k.id = s.sku_id
LEFT JOIN products p ON p.id = k.product_id
LEFT JOIN reference_files r ON r.id = s.sku_asset_id
LEFT JOIN scene_versions sv ON sv.id = s.scene_version_id
LEFT JOIN scenes sc ON sc.id = sv.scene_id
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id
ORDER BY ss.position;

-- name: ListStoryboardSourceAssets :many
SELECT a.shot_id, r.id, r.version, r.kind
FROM shot_source_assets a
JOIN reference_files r ON r.id = a.reference_file_id
WHERE a.brand_id = @brand_id
  AND a.shot_id IN (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = @version_id AND brand_id = @brand_id)
ORDER BY a.shot_id, r.version;

-- name: ListAvailableReferenceIDs :many
-- The files among ids that still exist: a file being purged or purged is no longer a Shot's asset.
SELECT id FROM reference_files WHERE brand_id = @brand_id AND purge_state = 'available' AND id = ANY(@ids::bigint[]);

-- name: ListShotAssetChoices :many
SELECT id, sku_id, version, kind, original_filename FROM reference_files
WHERE brand_id = @brand_id AND sku_id = ANY(@sku_ids::bigint[]) ORDER BY sku_id, version DESC;

-- name: ListShotSceneChoices :many
SELECT sc.id AS scene_id, sc.name, v.id, v.version
FROM scene_versions v JOIN scenes sc ON sc.id = v.scene_id
WHERE v.brand_id = @brand_id ORDER BY lower(sc.name), sc.id, v.version DESC;

-- name: GetStoryboardShotPosition :one
SELECT position FROM storyboard_shots WHERE storyboard_version_id = @version_id AND shot_id = @shot_id AND brand_id = @brand_id;

-- name: GetShot :one
SELECT id, ad_id, variant_id, role FROM shots WHERE id = @id AND brand_id = @brand_id;

-- name: UpdateShot :exec
UPDATE shots
SET duration_seconds = @duration_seconds, framing = @framing, action = @action, dialogue = @dialogue, audio_mode = @audio_mode,
    production_route = @production_route, route_chosen = @route_chosen, product_state = sqlc.narg('product_state'),
    sku_id = sqlc.narg('sku_id'), sku_asset_id = sqlc.narg('sku_asset_id'), scene_version_id = sqlc.narg('scene_version_id'),
    updated_at = @updated_at, version = version + 1
WHERE id = @id AND brand_id = @brand_id;

-- name: DeleteShotSourceAssets :exec
DELETE FROM shot_source_assets WHERE shot_id = @shot_id AND brand_id = @brand_id;

-- name: InsertShotSourceAssets :exec
INSERT INTO shot_source_assets (shot_id, brand_id, reference_file_id)
SELECT @shot_id::bigint, @brand_id::bigint, f FROM unnest(@reference_file_ids::bigint[]) AS f;

-- name: CountSKUReferenceFiles :one
-- How many of @ids are reference files of @sku_id in the Brand.
SELECT count(*) FROM reference_files WHERE brand_id = @brand_id AND sku_id = @sku_id AND id = ANY(@ids::bigint[]);

-- name: CountAdSKU :one
SELECT count(*) FROM ad_skus WHERE ad_id = @ad_id AND brand_id = @brand_id AND sku_id = @sku_id;

-- name: CountBrandSceneVersion :one
SELECT count(*) FROM scene_versions WHERE id = @id AND brand_id = @brand_id;

-- name: DuplicateShot :one
-- A copy of a Shot owned by @variant_id, with its Storyboard-independent specification.
INSERT INTO shots (brand_id, ad_id, variant_id, role, duration_seconds, framing, action, dialogue, audio_mode, production_route,
                   route_chosen, sku_id, sku_asset_id, scene_version_id, product_state)
SELECT s.brand_id, s.ad_id, @variant_id::bigint, s.role, s.duration_seconds, s.framing, s.action, s.dialogue, s.audio_mode, s.production_route,
       s.route_chosen, s.sku_id, s.sku_asset_id, s.scene_version_id, s.product_state
FROM shots s WHERE s.id = @id AND s.brand_id = @brand_id
RETURNING id;

-- name: CopyShotSourceAssets :exec
INSERT INTO shot_source_assets (shot_id, brand_id, reference_file_id)
SELECT @new_shot_id::bigint, a.brand_id, a.reference_file_id FROM shot_source_assets a WHERE a.shot_id = @shot_id AND a.brand_id = @brand_id;

-- name: ShiftStoryboardShots :exec
-- Makes room after @position for one more Shot.
UPDATE storyboard_shots SET position = position + 1
WHERE storyboard_version_id = @version_id AND brand_id = @brand_id AND position > @position;

-- name: ListStoryboardShotIDs :many
SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = @version_id AND brand_id = @brand_id ORDER BY position;

-- name: RemoveStoryboardShot :exec
-- The draft stops listing the Shot. Its shots row stays: other versions, Render Jobs, Takes, Cost Entries and forks refer to it.
DELETE FROM storyboard_shots WHERE storyboard_version_id = @version_id AND brand_id = @brand_id AND shot_id = @shot_id;

-- name: BumpStoryboardOrder :exec
-- The draft now lists other Shots or another order, so an order based on what it listed before is stale.
UPDATE storyboard_versions SET order_version = order_version + 1 WHERE id = @id AND brand_id = @brand_id;

-- name: ReorderStoryboardShots :exec
UPDATE storyboard_shots ss SET position = o.pos::int
FROM unnest(@shot_ids::bigint[]) WITH ORDINALITY AS o(shot_id, pos)
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id AND ss.shot_id = o.shot_id;

-- name: GetCampaignDraftBrief :one
-- What the script planner drafts from besides the SKUs, Scenes and Claims: the brief and the pinned Character's persona,
-- subject and physical description.
SELECT c.goal, c.audience, c.target_duration_seconds, c.language, c.tone, c.cta, ch.name AS character_name, ch.persona,
       v.subject, v.physical_description
FROM campaigns c
JOIN character_versions v ON v.id = c.default_character_version_id
JOIN characters ch ON ch.id = v.character_id
WHERE c.id = @id AND c.brand_id = @brand_id;

-- name: ListCampaignSKUNames :many
-- Same order as GetAdDefaultSKU, so the first row is the SKU new Shots start on.
SELECT k.id, k.name, p.name AS product_name
FROM campaign_skus cs JOIN skus k ON k.id = cs.sku_id JOIN products p ON p.id = k.product_id
WHERE cs.campaign_id = @campaign_id AND cs.brand_id = @brand_id
ORDER BY lower(k.name), k.id;

-- name: InsertStoryboardDraft :one
-- Committed before the planner is called, so a paid call always has its row.
INSERT INTO storyboard_drafts (brand_id, campaign_id, status, provider, estimated_cost_micros, created_by)
VALUES (@brand_id, @campaign_id, 'pending', @provider, @estimated_cost_micros, @created_by)
RETURNING id;

-- name: CompleteStoryboardDraft :exec
-- The Provider answered and charged: keep the actual cost whatever happens to the draft next.
UPDATE storyboard_drafts SET model = @model, actual_cost_micros = @actual_cost_micros, cost_source = @cost_source WHERE id = @id AND brand_id = @brand_id;

-- name: FailStoryboardDraft :exec
UPDATE storyboard_drafts SET status = 'failed', failure_code = @failure_code WHERE id = @id AND brand_id = @brand_id AND status = 'pending';

-- name: LinkStoryboardDraft :exec
UPDATE storyboard_drafts SET status = 'succeeded', ad_id = @ad_id WHERE id = @id AND brand_id = @brand_id AND status = 'pending';

-- name: GetAdDraft :one
SELECT provider, model, estimated_cost_micros, actual_cost_micros, cost_source FROM storyboard_drafts WHERE ad_id = @ad_id AND brand_id = @brand_id;

-- name: InsertShotClaims :exec
INSERT INTO shot_claims (shot_id, brand_id, claim_id) SELECT @shot_id::bigint, @brand_id::bigint, c FROM unnest(@claim_ids::bigint[]) AS c;
