-- Cost totals in micro-USD, summed from the cost_ledger view (ADR 0013). Agency Overhead (brand_id NULL) is never part of a
-- Brand or Client total. Only an Agency Admin may see a total: the caller checks it, these only sum. An actual cost not yet known counts as 0.

-- name: ClientCosts :many
-- Per Client, over all its Brands.
SELECT b.client_id,
       COALESCE(sum(l.estimated_micros), 0)::bigint AS estimated_micros,
       COALESCE(sum(l.actual_micros), 0)::bigint AS actual_micros
FROM cost_ledger l
JOIN brands b ON b.id = l.brand_id
GROUP BY b.client_id;

-- name: CostTotal :one
-- Everything of every Brand; Agency Overhead excluded.
SELECT COALESCE(sum(estimated_micros), 0)::bigint AS estimated_micros,
       COALESCE(sum(actual_micros), 0)::bigint AS actual_micros
FROM cost_ledger
WHERE brand_id IS NOT NULL;

-- name: BrandCosts :many
-- Per Brand, optionally of one Client or one Brand. A Brand without Cost Entries is listed with zeros.
SELECT b.id AS brand_id,
       COALESCE(sum(l.estimated_micros), 0)::bigint AS estimated_micros,
       COALESCE(sum(l.actual_micros), 0)::bigint AS actual_micros
FROM brands b
LEFT JOIN cost_ledger l ON l.brand_id = b.id
WHERE (sqlc.narg('client_id')::bigint IS NULL OR b.client_id = sqlc.narg('client_id'))
  AND (sqlc.narg('brand_id')::bigint IS NULL OR b.id = sqlc.narg('brand_id'))
GROUP BY b.id;

-- name: AgencyOverheadCost :one
SELECT COALESCE(sum(estimated_micros), 0)::bigint AS estimated_micros, COALESCE(sum(actual_micros), 0)::bigint AS actual_micros
FROM cost_ledger
WHERE brand_id IS NULL;

-- name: CampaignCosts :many
-- Per Campaign of a Brand: the total of every Cost Entry once, the part that is shared Shots (charged once, to the Ad), and
-- the part that is Automated QC calls.
SELECT campaign_id,
       COALESCE(sum(estimated_micros), 0)::bigint AS estimated_micros,
       COALESCE(sum(actual_micros), 0)::bigint AS actual_micros,
       COALESCE(sum(estimated_micros) FILTER (WHERE shared), 0)::bigint AS shared_estimated_micros,
       COALESCE(sum(actual_micros) FILTER (WHERE shared), 0)::bigint AS shared_actual_micros,
       COALESCE(sum(estimated_micros) FILTER (WHERE qc), 0)::bigint AS qc_estimated_micros,
       COALESCE(sum(actual_micros) FILTER (WHERE qc), 0)::bigint AS qc_actual_micros
FROM cost_ledger
WHERE brand_id = @brand_id::bigint AND campaign_id IS NOT NULL -- a Character Study belongs to no Campaign
GROUP BY campaign_id;

-- name: AdCosts :many
-- Per Ad of a Campaign, like CampaignCosts.
SELECT ad_id,
       COALESCE(sum(estimated_micros), 0)::bigint AS estimated_micros,
       COALESCE(sum(actual_micros), 0)::bigint AS actual_micros,
       COALESCE(sum(estimated_micros) FILTER (WHERE shared), 0)::bigint AS shared_estimated_micros,
       COALESCE(sum(actual_micros) FILTER (WHERE shared), 0)::bigint AS shared_actual_micros,
       COALESCE(sum(estimated_micros) FILTER (WHERE qc), 0)::bigint AS qc_estimated_micros,
       COALESCE(sum(actual_micros) FILTER (WHERE qc), 0)::bigint AS qc_actual_micros
FROM cost_ledger
WHERE brand_id = @brand_id::bigint AND campaign_id = @campaign_id::bigint AND ad_id IS NOT NULL
GROUP BY ad_id;

-- name: VariantCosts :many
-- Per Variant, its own Shots only: a shared Shot is never summed into a Variant.
SELECT variant_id,
       COALESCE(sum(estimated_micros), 0)::bigint AS estimated_micros,
       COALESCE(sum(actual_micros), 0)::bigint AS actual_micros
FROM cost_ledger
WHERE brand_id = @brand_id::bigint AND campaign_id = @campaign_id::bigint AND variant_id IS NOT NULL
GROUP BY variant_id;
