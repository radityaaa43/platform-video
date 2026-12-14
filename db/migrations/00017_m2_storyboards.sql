-- +goose Up
-- M2 step 4: the Ad, its Variants and their draft Storyboard Versions. An Ad is one core message of a Campaign and owns
-- the Shots its Variants share (product reveal, demonstration, result detail); each Variant owns its hook and CTA
-- Shots. A Storyboard Version lists, in order, the Shots one Variant shows, so a shared Shot is one row referenced by
-- every Variant. The Ad pins the Character Version and SKUs it inherits from the Campaign, so a later change to the
-- Campaign does not move a Storyboard already written. Every table carries brand_id and its keys include it, so a row
-- can only reference rows of its own Brand.

-- Composite keys the new tables reference.
ALTER TABLE reference_files ADD CONSTRAINT reference_files_id_brand_id_key UNIQUE (id, brand_id);
ALTER TABLE reference_files ADD CONSTRAINT reference_files_id_sku_id_key UNIQUE (id, sku_id);
ALTER TABLE scene_versions ADD CONSTRAINT scene_versions_id_brand_id_key UNIQUE (id, brand_id);

CREATE TABLE ads (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id             bigint NOT NULL,
    campaign_id          bigint NOT NULL,
    core_message         text NOT NULL CHECK (btrim(core_message) <> '' AND char_length(core_message) <= 500),
    character_version_id bigint NOT NULL REFERENCES character_versions (id),
    created_by           bigint NOT NULL REFERENCES users (id),
    created_at           timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (campaign_id, brand_id) REFERENCES campaigns (id, brand_id),
    UNIQUE (id, brand_id)
);
CREATE INDEX ads_campaign_idx ON ads (campaign_id);
CREATE INDEX ads_brand_id_idx ON ads (brand_id);
CREATE INDEX ads_character_version_idx ON ads (character_version_id);

CREATE TABLE ad_skus (
    ad_id    bigint NOT NULL,
    brand_id bigint NOT NULL,
    sku_id   bigint NOT NULL,
    PRIMARY KEY (ad_id, sku_id),
    FOREIGN KEY (ad_id, brand_id) REFERENCES ads (id, brand_id),
    FOREIGN KEY (sku_id, brand_id) REFERENCES skus (id, brand_id)
);
CREATE INDEX ad_skus_sku_idx ON ad_skus (sku_id);
CREATE INDEX ad_skus_brand_id_idx ON ad_skus (brand_id);

CREATE TABLE variants (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint NOT NULL,
    ad_id      bigint NOT NULL,
    position   integer NOT NULL CHECK (position >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (ad_id, brand_id) REFERENCES ads (id, brand_id),
    UNIQUE (ad_id, position),
    UNIQUE (id, brand_id),
    UNIQUE (id, ad_id)
);
CREATE INDEX variants_brand_id_idx ON variants (brand_id);

-- A Shot's owner is the Ad (variant_id NULL, shared) or one Variant of that Ad. The creative specification may be
-- changed here only while every Storyboard Version that lists the Shot is a draft; locking and forking come later.
CREATE TABLE shots (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id         bigint NOT NULL,
    ad_id            bigint NOT NULL,
    variant_id       bigint,
    role             text NOT NULL CHECK (role IN ('hook', 'product_reveal', 'demonstration', 'result_detail', 'cta')),
    duration_seconds integer NOT NULL CHECK (duration_seconds BETWEEN 1 AND 60), -- a target, not a measurement
    framing          text NOT NULL DEFAULT '' CHECK (framing IN ('', 'wide', 'medium', 'close_up')),
    action           text NOT NULL DEFAULT '' CHECK (char_length(action) <= 1000),
    dialogue         text NOT NULL DEFAULT '' CHECK (char_length(dialogue) <= 1000),
    audio_mode       text NOT NULL CHECK (audio_mode IN ('talking', 'voice_over', 'silent')),
    production_route text NOT NULL CHECK (production_route IN ('full_ai', 'hybrid', 'real_footage', 'motion_transfer')),
    -- false: production_route follows the suggestion from the action's risk and is recomputed on each change.
    route_chosen     boolean NOT NULL DEFAULT false,
    sku_id           bigint,
    sku_asset_id     bigint,
    scene_version_id bigint,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (ad_id, brand_id) REFERENCES ads (id, brand_id),
    FOREIGN KEY (variant_id, ad_id) REFERENCES variants (id, ad_id),
    FOREIGN KEY (sku_id, brand_id) REFERENCES skus (id, brand_id),
    FOREIGN KEY (sku_asset_id, sku_id) REFERENCES reference_files (id, sku_id),
    FOREIGN KEY (scene_version_id, brand_id) REFERENCES scene_versions (id, brand_id),
    CHECK (sku_asset_id IS NULL OR sku_id IS NOT NULL),
    UNIQUE (id, brand_id)
);
CREATE INDEX shots_ad_idx ON shots (ad_id);
CREATE INDEX shots_variant_idx ON shots (variant_id);
CREATE INDEX shots_brand_id_idx ON shots (brand_id);
CREATE INDEX shots_sku_idx ON shots (sku_id);
CREATE INDEX shots_scene_version_idx ON shots (scene_version_id); -- the Scene library counts Shots per version

CREATE TABLE shot_source_assets (
    shot_id           bigint NOT NULL,
    brand_id          bigint NOT NULL,
    reference_file_id bigint NOT NULL,
    PRIMARY KEY (shot_id, reference_file_id),
    FOREIGN KEY (shot_id, brand_id) REFERENCES shots (id, brand_id),
    FOREIGN KEY (reference_file_id, brand_id) REFERENCES reference_files (id, brand_id)
);
CREATE INDEX shot_source_assets_file_idx ON shot_source_assets (reference_file_id);
CREATE INDEX shot_source_assets_brand_id_idx ON shot_source_assets (brand_id);

CREATE TABLE storyboard_versions (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint NOT NULL,
    variant_id bigint NOT NULL,
    version    integer NOT NULL CHECK (version > 0),
    created_by bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (variant_id, brand_id) REFERENCES variants (id, brand_id),
    UNIQUE (variant_id, version),
    UNIQUE (id, brand_id)
);
CREATE INDEX storyboard_versions_brand_id_idx ON storyboard_versions (brand_id);

CREATE TABLE storyboard_shots (
    storyboard_version_id bigint NOT NULL,
    brand_id              bigint NOT NULL,
    shot_id               bigint NOT NULL,
    position              integer NOT NULL CHECK (position >= 1),
    PRIMARY KEY (storyboard_version_id, shot_id),
    -- Deferred, so one statement can renumber the whole list.
    UNIQUE (storyboard_version_id, position) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (storyboard_version_id, brand_id) REFERENCES storyboard_versions (id, brand_id),
    FOREIGN KEY (shot_id, brand_id) REFERENCES shots (id, brand_id)
);
CREATE INDEX storyboard_shots_shot_idx ON storyboard_shots (shot_id);
CREATE INDEX storyboard_shots_brand_id_idx ON storyboard_shots (brand_id);

-- +goose Down
DROP TABLE storyboard_shots, storyboard_versions, shot_source_assets, shots, variants, ad_skus, ads;
ALTER TABLE scene_versions DROP CONSTRAINT scene_versions_id_brand_id_key;
ALTER TABLE reference_files DROP CONSTRAINT reference_files_id_sku_id_key;
ALTER TABLE reference_files DROP CONSTRAINT reference_files_id_brand_id_key;
