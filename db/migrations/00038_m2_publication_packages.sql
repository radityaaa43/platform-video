-- +goose Up
-- M2 step 4 / M3: Brand accounts and Publication Packages. A Brand account is where a Brand publishes on one channel; until
-- OAuth exists every one is recorded by hand (mode 'manual'), and mode 'api' is only reserved for the connection work.
--
-- A Publication Package is one Video Version for one account (ADR 0004). publication_packages is that identity, created once
-- per (Video Version, account) when Final Video QC passes; publication_package_versions holds what it says. A draft version
-- is edited in place. Once submitted, a version is never updated: a change inserts the next version as a new draft. The
-- application guards this with `WHERE status = 'draft'` on every update, like Storyboard Versions; the partial unique
-- index allows one open draft per package. AI Disclosure is always on: the column exists so a version records it, and its
-- CHECK refuses false.
--
-- The Approved Claims a caption cites are recorded with the version of the Claim in force, so the caption can be traced to
-- exactly what was approved. A caption Provider call is paid and may repeat on one draft, so each call is its own
-- caption_drafts row with its estimated and actual cost (ADR 0013), joined into cost_ledger below.
-- Data impact: additive only (new tables and a replaced view); recovery is the Down section.

CREATE TABLE brand_accounts (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint NOT NULL REFERENCES brands (id),
    channel    text NOT NULL CHECK (channel IN ('instagram', 'tiktok')),
    handle     text NOT NULL CHECK (btrim(handle) <> '' AND char_length(handle) <= 100),
    mode       text NOT NULL DEFAULT 'manual' CHECK (mode IN ('manual', 'api')),
    created_by bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, brand_id)
);
CREATE UNIQUE INDEX brand_accounts_handle_idx ON brand_accounts (brand_id, channel, lower(handle));
CREATE INDEX brand_accounts_created_by_idx ON brand_accounts (created_by);

CREATE TABLE publication_packages (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id         bigint NOT NULL,
    video_version_id bigint NOT NULL,
    account_id       bigint NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (video_version_id, brand_id) REFERENCES video_versions (id, brand_id),
    FOREIGN KEY (account_id, brand_id) REFERENCES brand_accounts (id, brand_id),
    UNIQUE (video_version_id, account_id),
    UNIQUE (id, brand_id)
);
CREATE INDEX publication_packages_brand_id_idx ON publication_packages (brand_id);
CREATE INDEX publication_packages_account_idx ON publication_packages (account_id, brand_id);

CREATE TABLE publication_package_versions (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id       bigint NOT NULL,
    package_id     bigint NOT NULL,
    version        integer NOT NULL CHECK (version > 0),
    status         text NOT NULL CHECK (status IN ('draft', 'submitted')),
    caption        text NOT NULL DEFAULT '' CHECK (char_length(caption) <= 2200),
    caption_source text NOT NULL DEFAULT 'none' CHECK (caption_source IN ('none', 'ai', 'editor')),
    cover_ms       integer NOT NULL DEFAULT 0 CHECK (cover_ms >= 0),
    ai_disclosure  boolean NOT NULL DEFAULT true CHECK (ai_disclosure),
    created_by     bigint NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    submitted_by   bigint REFERENCES users (id),
    submitted_at   timestamptz,
    FOREIGN KEY (package_id, brand_id) REFERENCES publication_packages (id, brand_id),
    UNIQUE (package_id, version),
    UNIQUE (id, brand_id),
    CHECK ((status = 'submitted') = (submitted_at IS NOT NULL)),
    CHECK ((status = 'submitted') = (submitted_by IS NOT NULL)),
    CHECK ((caption_source = 'none') = (caption = ''))
);
CREATE UNIQUE INDEX publication_package_versions_one_draft_idx ON publication_package_versions (package_id) WHERE status = 'draft';
CREATE INDEX publication_package_versions_brand_id_idx ON publication_package_versions (brand_id);
CREATE INDEX publication_package_versions_created_by_idx ON publication_package_versions (created_by);
CREATE INDEX publication_package_versions_submitted_by_idx ON publication_package_versions (submitted_by);

CREATE TABLE publication_package_claims (
    package_version_id bigint NOT NULL,
    brand_id           bigint NOT NULL,
    claim_id           bigint NOT NULL,
    claim_version      integer NOT NULL,
    PRIMARY KEY (package_version_id, claim_id),
    FOREIGN KEY (package_version_id, brand_id) REFERENCES publication_package_versions (id, brand_id),
    FOREIGN KEY (claim_id, brand_id) REFERENCES approved_claims (id, brand_id),
    FOREIGN KEY (claim_id, claim_version) REFERENCES approved_claim_versions (claim_id, version)
);
CREATE INDEX publication_package_claims_brand_id_idx ON publication_package_claims (brand_id);
CREATE INDEX publication_package_claims_claim_idx ON publication_package_claims (claim_id, claim_version);

CREATE TABLE caption_drafts (
    id                    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id              bigint NOT NULL,
    package_version_id    bigint NOT NULL,
    status                text NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed')),
    provider              text NOT NULL,
    model                 text NOT NULL DEFAULT '',
    estimated_cost_micros bigint NOT NULL CHECK (estimated_cost_micros >= 0),
    actual_cost_micros    bigint CHECK (actual_cost_micros >= 0),
    cost_source           text CHECK (cost_source IN ('provider', 'estimate')),
    failure_code          text,
    created_by            bigint NOT NULL REFERENCES users (id),
    created_at            timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (package_version_id, brand_id) REFERENCES publication_package_versions (id, brand_id),
    CHECK ((status = 'failed') = (failure_code IS NOT NULL)),
    CHECK ((actual_cost_micros IS NULL) = (cost_source IS NULL))
);
CREATE INDEX caption_drafts_brand_id_idx ON caption_drafts (brand_id);
CREATE INDEX caption_drafts_package_version_idx ON caption_drafts (package_version_id, brand_id);
CREATE INDEX caption_drafts_created_by_idx ON caption_drafts (created_by);

-- cost_ledger gains a fourth source: the caption Provider calls, charged to the Variant the package is of.
CREATE OR REPLACE VIEW cost_ledger AS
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

-- +goose Down
CREATE OR REPLACE VIEW cost_ledger AS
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
DROP TABLE caption_drafts, publication_package_claims, publication_package_versions, publication_packages, brand_accounts;
