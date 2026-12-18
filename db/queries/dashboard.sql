-- name: ListDashboardCampaigns :many
-- The Campaigns of the Brands where @user_id holds a Brand Assignment, whatever the role (an Agency Admin needs one too), nearest
-- deadline first. Each filter is optional; they combine with AND. held is true when one of the Campaign's Publication Intents is
-- under a Publication Hold (status held) or has an open Takedown Task, however many; it is only ever true in a Brand where the
-- user holds one of @publication_roles, the roles that may read publication.
-- shortcut: no paging; page it when a person is assigned to more than a few hundred Campaigns.
SELECT c.id, c.name, c.deadline, c.deliverable_target, c.brand_id, b.name AS brand_name, b.client_id, cl.name AS client_name,
       (SELECT count(*) FROM deliverable_variants dv WHERE dv.campaign_id = c.id AND dv.brand_id = c.brand_id)::int AS deliverables_delivered,
       (EXISTS (SELECT 1 FROM brand_assignments ba WHERE ba.user_id = @user_id::bigint AND ba.brand_id = c.brand_id AND ba.role = ANY(@publication_roles::text[]))
        AND EXISTS (SELECT 1 FROM intent_variants iv JOIN publication_intents i ON i.id = iv.intent_id AND i.brand_id = iv.brand_id
                    WHERE iv.campaign_id = c.id AND iv.brand_id = c.brand_id
                      AND (i.status = 'held' OR EXISTS (SELECT 1 FROM takedown_tasks t WHERE t.intent_id = i.id AND t.status = 'open'))))::boolean AS held
FROM campaigns c
JOIN brands b ON b.id = c.brand_id
JOIN clients cl ON cl.id = b.client_id
WHERE c.brand_id IN (SELECT ba.brand_id FROM brand_assignments ba WHERE ba.user_id = @user_id::bigint)
  AND (sqlc.narg('client_id')::bigint IS NULL OR b.client_id = sqlc.narg('client_id')::bigint)
  AND (sqlc.narg('brand_id')::bigint IS NULL OR c.brand_id = sqlc.narg('brand_id')::bigint)
  AND (sqlc.narg('owner_id')::bigint IS NULL OR c.created_by = sqlc.narg('owner_id')::bigint)
  AND (sqlc.narg('deadline')::date IS NULL OR c.deadline <= sqlc.narg('deadline')::date)
ORDER BY c.deadline, c.id;

-- name: ListDashboardOwners :many
-- Who created the Campaigns @user_id may see: the choices of the owner filter.
SELECT DISTINCT u.id, u.email
FROM campaigns c
JOIN users u ON u.id = c.created_by
WHERE c.brand_id IN (SELECT ba.brand_id FROM brand_assignments ba WHERE ba.user_id = @user_id::bigint)
ORDER BY u.email, u.id;

-- name: CountDashboardRecords :one
-- The two totals over the Campaigns named: approved Deliverables (a Variant once) and published Posts.
SELECT (SELECT count(*) FROM deliverable_variants dv WHERE dv.campaign_id = ANY(@campaign_ids::bigint[]))::int AS deliverables,
       (SELECT count(*) FROM intent_variants iv JOIN publication_intents i ON i.id = iv.intent_id AND i.brand_id = iv.brand_id
        WHERE i.status = 'published' AND iv.campaign_id = ANY(@campaign_ids::bigint[]))::int AS posts;

-- name: ListDashboardDeliverables :many
-- The approved Deliverables behind the total, one row per Variant, in the order of the Campaigns' deadlines.
SELECT dv.variant_id, var.position AS variant_position, dv.ad_id, ad.core_message, dv.campaign_id, c.name AS campaign_name, dv.brand_id, b.name AS brand_name
FROM deliverable_variants dv
JOIN variants var ON var.id = dv.variant_id AND var.brand_id = dv.brand_id
JOIN ads ad ON ad.id = dv.ad_id AND ad.brand_id = dv.brand_id
JOIN campaigns c ON c.id = dv.campaign_id AND c.brand_id = dv.brand_id
JOIN brands b ON b.id = dv.brand_id
WHERE dv.campaign_id = ANY(@campaign_ids::bigint[])
ORDER BY c.deadline, c.id, dv.ad_id, var.position;

-- name: ListDashboardPosts :many
-- The published Posts behind the total, newest first, each with its channel account and the Variant it is of.
SELECT i.id AS intent_id, a.channel, a.handle, i.published_at, iv.variant_id, var.position AS variant_position, iv.ad_id, ad.core_message,
       iv.campaign_id, c.name AS campaign_name, iv.brand_id, b.name AS brand_name
FROM intent_variants iv
JOIN publication_intents i ON i.id = iv.intent_id AND i.brand_id = iv.brand_id
JOIN brand_accounts a ON a.id = i.account_id AND a.brand_id = i.brand_id
JOIN variants var ON var.id = iv.variant_id AND var.brand_id = iv.brand_id
JOIN ads ad ON ad.id = iv.ad_id AND ad.brand_id = iv.brand_id
JOIN campaigns c ON c.id = iv.campaign_id AND c.brand_id = iv.brand_id
JOIN brands b ON b.id = iv.brand_id
WHERE i.status = 'published' AND iv.campaign_id = ANY(@campaign_ids::bigint[])
ORDER BY i.published_at DESC, i.id DESC;
