-- +goose Up
-- M4: the Dashboard counts approved Deliverables and published Posts per Campaign (#147). The two definitions live here once, as
-- views, so the Brand's Campaign list, the Dashboard totals and the lists behind them cannot drift apart.
-- deliverable_variants is a Variant with a package that passed QC (a package exists only after Final Video QC PASS) and its
-- mandate: submitted under a mandate that waives Approval, or completed by its Approval Policy, with no Revision Request on it.
-- However many packages and channels a Variant has, it is one row. intent_variants places each Publication Intent on the Variant
-- and Campaign of its package; a Post is such an intent with status published.
-- Data impact: additive (two views over existing tables, no data change). Recovery is the Down section.

CREATE VIEW deliverable_variants WITH (security_invoker = true) AS
SELECT DISTINCT var.id AS variant_id, var.brand_id, ad.id AS ad_id, ad.campaign_id
FROM ads ad
JOIN variants var ON var.ad_id = ad.id AND var.brand_id = ad.brand_id
JOIN storyboard_versions sv ON sv.variant_id = var.id AND sv.brand_id = var.brand_id
JOIN video_versions vv ON vv.storyboard_version_id = sv.id AND vv.brand_id = sv.brand_id
JOIN publication_packages p ON p.video_version_id = vv.id AND p.brand_id = vv.brand_id
JOIN publication_package_versions pv ON pv.package_id = p.id AND pv.brand_id = p.brand_id AND pv.status = 'submitted'
JOIN brand_mandate_versions m ON m.id = pv.mandate_id AND m.brand_id = pv.brand_id
WHERE NOT EXISTS (SELECT 1 FROM package_approvals r WHERE r.package_version_id = pv.id AND r.decision = 'revision_requested')
  AND (NOT m.approval_and_qc_required OR EXISTS (SELECT 1 FROM package_approvals a WHERE a.package_version_id = pv.id AND a.completes));

CREATE VIEW intent_variants WITH (security_invoker = true) AS
SELECT i.id AS intent_id, i.brand_id, var.id AS variant_id, ad.id AS ad_id, ad.campaign_id
FROM publication_intents i
JOIN publication_packages p ON p.id = i.package_id AND p.brand_id = i.brand_id
JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id AND sv.brand_id = vv.brand_id
JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id;

-- +goose Down
DROP VIEW intent_variants;
DROP VIEW deliverable_variants;
