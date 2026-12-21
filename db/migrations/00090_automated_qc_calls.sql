-- +goose Up
-- Spec #180, ticket #233: the cost of each paid Automated QC call (ADR-0013). A call has no Render Job, so it is recorded
-- on its own: the estimate before it is sent, so no failure after the send can hide it, and the actual cost Claude reports
-- in the transaction that records its decision. An ambiguous call keeps its estimate, actual NULL, until reconciled. It is
-- charged to the Campaign and Variant of the Take or Video Version it judged; a shared Shot's Take is charged to the Ad.
-- cost_ledger gains a fifth source and a qc column, so a Campaign view can show the QC part.
-- Data impact: additive (one new empty table, one view column appended); recovery is the Down section.

CREATE TABLE automated_qc_calls (
    id                    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id              bigint NOT NULL,
    take_id               bigint,
    video_version_id      bigint,
    estimated_cost_micros bigint NOT NULL CHECK (estimated_cost_micros >= 0),
    actual_cost_micros    bigint CHECK (actual_cost_micros >= 0),
    cost_source           text CHECK (cost_source IN ('provider', 'estimate')),
    created_at            timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (take_id, brand_id) REFERENCES takes (id, brand_id),
    FOREIGN KEY (video_version_id, brand_id) REFERENCES video_versions (id, brand_id),
    CHECK ((take_id IS NULL) <> (video_version_id IS NULL)),
    CHECK ((actual_cost_micros IS NULL) = (cost_source IS NULL))
);
CREATE INDEX automated_qc_calls_brand_id_idx ON automated_qc_calls (brand_id);
CREATE INDEX automated_qc_calls_take_idx ON automated_qc_calls (take_id, brand_id);
CREATE INDEX automated_qc_calls_video_version_idx ON automated_qc_calls (video_version_id, brand_id);

CREATE OR REPLACE VIEW cost_ledger AS
SELECT ce.brand_id, ce.campaign_id, s.ad_id, s.variant_id, (s.variant_id IS NULL) AS shared,
       ce.estimated_micros, ce.actual_micros, false AS qc
FROM cost_entries ce
JOIN shots s ON s.id = ce.shot_id
UNION ALL
SELECT brand_id, campaign_id, ad_id, NULL::bigint, false, estimated_cost_micros, actual_cost_micros, false
FROM storyboard_drafts
UNION ALL
SELECT NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint, false, estimated_cost_micros, actual_cost_micros, false
FROM render_jobs
WHERE brand_id IS NULL
UNION ALL
SELECT cd.brand_id, ad.campaign_id, ad.id, var.id, false, cd.estimated_cost_micros, cd.actual_cost_micros, false
FROM caption_drafts cd
JOIN publication_package_versions pv ON pv.id = cd.package_version_id AND pv.brand_id = cd.brand_id
JOIN publication_packages p ON p.id = pv.package_id AND p.brand_id = pv.brand_id
JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id AND sv.brand_id = vv.brand_id
JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id
UNION ALL
SELECT c.brand_id, ad.campaign_id, ad.id, s.variant_id, (s.variant_id IS NULL), c.estimated_cost_micros, c.actual_cost_micros, true
FROM automated_qc_calls c
JOIN takes t ON t.id = c.take_id AND t.brand_id = c.brand_id
JOIN shots s ON s.id = t.shot_id AND s.brand_id = t.brand_id
JOIN ads ad ON ad.id = s.ad_id AND ad.brand_id = s.brand_id
UNION ALL
SELECT c.brand_id, ad.campaign_id, ad.id, var.id, false, c.estimated_cost_micros, c.actual_cost_micros, true
FROM automated_qc_calls c
JOIN video_versions vv ON vv.id = c.video_version_id AND vv.brand_id = c.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id AND sv.brand_id = vv.brand_id
JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id;

-- +goose Down
-- A view column cannot be dropped in place: the view is made again as 00038 left it.
DROP VIEW cost_ledger;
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
WHERE brand_id IS NULL
UNION ALL
SELECT cd.brand_id, ad.campaign_id, ad.id, var.id, false, cd.estimated_cost_micros, cd.actual_cost_micros
FROM caption_drafts cd
JOIN publication_package_versions pv ON pv.id = cd.package_version_id AND pv.brand_id = cd.brand_id
JOIN publication_packages p ON p.id = pv.package_id AND p.brand_id = pv.brand_id
JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id AND sv.brand_id = vv.brand_id
JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id;
DROP TABLE automated_qc_calls;
