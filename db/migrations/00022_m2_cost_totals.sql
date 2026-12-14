-- +goose Up
-- M2 cost totals (ADR 0013): every Cost Entry in one view, so a total is one SQL sum. Three sources: the Cost Entry of a
-- Render Job, an AI storyboard draft operation, and an M1 Provider-validation Render Job, which names no Brand and is
-- Agency Overhead (brand_id NULL). A Shot owned by the Ad (variant_id NULL) is shared: it is charged once, to the Ad.
-- Data impact: a view only, nothing stored changes; recovery is the Down section.

CREATE VIEW cost_ledger AS
SELECT ce.brand_id, ce.campaign_id, s.ad_id, s.variant_id, (s.variant_id IS NULL) AS shared,
       ce.estimated_micros, ce.actual_micros
FROM cost_entries ce
JOIN shots s ON s.id = ce.shot_id
UNION ALL
SELECT brand_id, campaign_id, ad_id, NULL::bigint, false, estimated_cost_micros, actual_cost_micros
FROM storyboard_drafts
UNION ALL
SELECT NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint, false, estimated_cost_micros, actual_cost_micros
FROM render_jobs
WHERE brand_id IS NULL;

-- +goose Down
DROP VIEW cost_ledger;
