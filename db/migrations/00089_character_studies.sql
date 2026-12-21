-- +goose Up
-- Spec #180, ticket #194 (ADR-0014): a Render Job and its Cost Entry belong either to a Shot or to a draft Character
-- Version, never both. A Character Version's job is a master-portrait Character Study: its Cost Entry names the
-- Character's Brand, or no Brand for an Agency-owned Character (Agency Overhead), and never a Campaign, Variant or Shot.
-- Each Study is one immutable row linked to its Render Job; its image is set once, when the job succeeds.
-- Data impact: additive columns and a new table; the relaxed NOT NULLs and replaced CHECKs keep every existing row valid
-- (the CHECKs scan render_jobs and cost_entries once). cost_ledger now counts a Character Version's Cost Entry once:
-- through cost_entries, and not again as an M1 job without a Brand. Recovery is the Down section, which first deletes
-- every Character Study with its Render Job, attempts and Cost Entry.

ALTER TABLE render_jobs
    ADD COLUMN character_version_id bigint REFERENCES character_versions (id),
    ADD FOREIGN KEY (character_version_id, brand_id) REFERENCES character_versions (id, brand_id),
    DROP CONSTRAINT render_jobs_refs_check,
    -- A Shot's job names its Brand, Campaign, Variant and Shot (an M1 job none of them); a Character Version's job none
    -- but the Brand, which is NULL for an Agency-owned Character.
    ADD CONSTRAINT render_jobs_refs_check CHECK (CASE WHEN character_version_id IS NULL
        THEN (brand_id IS NULL) = (campaign_id IS NULL) AND (brand_id IS NULL) = (variant_id IS NULL) AND (brand_id IS NULL) = (shot_id IS NULL)
        ELSE campaign_id IS NULL AND variant_id IS NULL AND shot_id IS NULL END),
    DROP CONSTRAINT render_jobs_step_check,
    ADD CONSTRAINT render_jobs_step_check CHECK (step IN ('voice', 'talking_video', 'keyframe', 'image_to_video', 'motion_transfer', 'master_portrait')),
    ADD CONSTRAINT render_jobs_character_step_check CHECK ((step = 'master_portrait') = (character_version_id IS NOT NULL));
CREATE INDEX render_jobs_character_version_idx ON render_jobs (character_version_id);

ALTER TABLE cost_entries
    ALTER COLUMN brand_id DROP NOT NULL,
    ALTER COLUMN campaign_id DROP NOT NULL,
    ALTER COLUMN variant_id DROP NOT NULL,
    ALTER COLUMN shot_id DROP NOT NULL,
    ADD COLUMN character_version_id bigint REFERENCES character_versions (id),
    ADD FOREIGN KEY (character_version_id, brand_id) REFERENCES character_versions (id, brand_id),
    ADD CONSTRAINT cost_entries_owner_check CHECK (CASE WHEN character_version_id IS NULL
        THEN brand_id IS NOT NULL AND campaign_id IS NOT NULL AND variant_id IS NOT NULL AND shot_id IS NOT NULL
        ELSE campaign_id IS NULL AND variant_id IS NULL AND shot_id IS NULL END);
CREATE INDEX cost_entries_character_version_idx ON cost_entries (character_version_id);

CREATE TABLE character_studies (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id             bigint,
    character_version_id bigint NOT NULL REFERENCES character_versions (id),
    render_job_id        bigint NOT NULL UNIQUE REFERENCES render_jobs (id),
    created_by           bigint NOT NULL REFERENCES users (id),
    created_at           timestamptz NOT NULL DEFAULT now(),
    -- The image, set once when the job succeeds; all NULL until then and for a refused or failed Study.
    object_key           text,
    content_type         text CHECK (content_type IN ('image/png', 'image/jpeg')),
    size_bytes           bigint CHECK (size_bytes > 0),
    sha256               text CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    width                integer CHECK (width > 0),
    height               integer CHECK (height > 0),
    FOREIGN KEY (character_version_id, brand_id) REFERENCES character_versions (id, brand_id),
    CHECK ((object_key IS NULL) = (content_type IS NULL) AND (object_key IS NULL) = (size_bytes IS NULL)
        AND (object_key IS NULL) = (sha256 IS NULL) AND (object_key IS NULL) = (width IS NULL) AND (object_key IS NULL) = (height IS NULL))
);
CREATE INDEX character_studies_version_idx ON character_studies (character_version_id);
CREATE INDEX character_studies_brand_id_idx ON character_studies (brand_id);
CREATE INDEX character_studies_created_by_idx ON character_studies (created_by);

-- Keeps the qc column and the Automated QC arms 00090 added.
CREATE OR REPLACE VIEW cost_ledger AS
SELECT ce.brand_id, ce.campaign_id, s.ad_id, s.variant_id, (s.id IS NOT NULL AND s.variant_id IS NULL) AS shared,
       ce.estimated_micros, ce.actual_micros, false AS qc
FROM cost_entries ce
LEFT JOIN shots s ON s.id = ce.shot_id
UNION ALL
SELECT brand_id, campaign_id, ad_id, NULL::bigint, false, estimated_cost_micros, actual_cost_micros, false
FROM storyboard_drafts
UNION ALL
SELECT NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint, false, estimated_cost_micros, actual_cost_micros, false
FROM render_jobs
WHERE brand_id IS NULL AND character_version_id IS NULL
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
-- The view as 00090 left it.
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
DROP TABLE character_studies;
DELETE FROM cost_entries WHERE character_version_id IS NOT NULL;
DELETE FROM render_job_attempts WHERE render_job_id IN (SELECT id FROM render_jobs WHERE character_version_id IS NOT NULL);
DELETE FROM render_jobs WHERE character_version_id IS NOT NULL;
ALTER TABLE cost_entries DROP CONSTRAINT cost_entries_owner_check, DROP COLUMN character_version_id,
    ALTER COLUMN shot_id SET NOT NULL, ALTER COLUMN variant_id SET NOT NULL, ALTER COLUMN campaign_id SET NOT NULL,
    ALTER COLUMN brand_id SET NOT NULL;
ALTER TABLE render_jobs DROP CONSTRAINT render_jobs_character_step_check, DROP CONSTRAINT render_jobs_step_check,
    ADD CONSTRAINT render_jobs_step_check CHECK (step IN ('voice', 'talking_video', 'keyframe', 'image_to_video', 'motion_transfer')),
    DROP CONSTRAINT render_jobs_refs_check, DROP COLUMN character_version_id,
    ADD CONSTRAINT render_jobs_refs_check CHECK ((brand_id IS NULL) = (campaign_id IS NULL)
        AND (brand_id IS NULL) = (variant_id IS NULL) AND (brand_id IS NULL) = (shot_id IS NULL));
