-- +goose Up
-- M2 step 4: the Campaign and its Workflow V2 brief (Step 06). A Campaign belongs to one Brand and pins a default
-- Character Version and a set of that Brand's SKUs. The Character Version may be Agency-owned (brand_id NULL), so it
-- is referenced by its id alone; the service checks that it is locked and that the Brand may use it (a Brand's own
-- Character, or an Agency one covered by a valid Usage Grant) every time the pin is written.

CREATE TABLE campaigns (
    id                           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id                     bigint NOT NULL REFERENCES brands (id),
    name                         text NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 100),
    goal                         text NOT NULL CHECK (btrim(goal) <> '' AND char_length(goal) <= 1000),
    audience                     text NOT NULL CHECK (btrim(audience) <> '' AND char_length(audience) <= 1000),
    channels                     text[] NOT NULL CHECK (cardinality(channels) > 0 AND channels <@ ARRAY['instagram', 'tiktok']),
    target_duration_seconds      integer NOT NULL CHECK (target_duration_seconds BETWEEN 5 AND 180),
    language                     text NOT NULL CHECK (language IN ('id', 'en')),
    tone                         text NOT NULL CHECK (btrim(tone) <> '' AND char_length(tone) <= 300),
    cta                          text NOT NULL CHECK (btrim(cta) <> '' AND char_length(cta) <= 300),
    deadline                     date NOT NULL,
    deliverable_target           integer NOT NULL CHECK (deliverable_target BETWEEN 1 AND 1000),
    default_character_version_id bigint NOT NULL REFERENCES character_versions (id),
    created_by                   bigint NOT NULL REFERENCES users (id),
    created_at                   timestamptz NOT NULL DEFAULT now(),
    updated_at                   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, brand_id)
);
-- Names are unique in a Brand ignoring case and surrounding spaces; the app stores them trimmed.
CREATE UNIQUE INDEX campaigns_brand_name_key ON campaigns (brand_id, lower(btrim(name)));
CREATE INDEX campaigns_character_version_idx ON campaigns (default_character_version_id);

CREATE TABLE campaign_skus (
    campaign_id bigint NOT NULL,
    brand_id    bigint NOT NULL,
    sku_id      bigint NOT NULL,
    PRIMARY KEY (campaign_id, sku_id),
    -- Both keys carry brand_id, so a Campaign can only hold SKUs of its own Brand.
    FOREIGN KEY (campaign_id, brand_id) REFERENCES campaigns (id, brand_id),
    FOREIGN KEY (sku_id, brand_id) REFERENCES skus (id, brand_id)
);
CREATE INDEX campaign_skus_sku_idx ON campaign_skus (sku_id);
CREATE INDEX campaign_skus_brand_id_idx ON campaign_skus (brand_id);

-- +goose Down
DROP TABLE campaign_skus, campaigns;
