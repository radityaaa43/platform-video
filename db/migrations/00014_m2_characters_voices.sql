-- +goose Up
-- M2 step 2: the Character and Voice library. brand_id is NULL for an Agency-owned Character or Voice, which a Brand
-- may use only through a Usage Grant. A Character Version is a draft until its acceptance gate passes and it is
-- locked; a Voice Version is locked from the moment it is saved. The service refuses every change to a locked
-- Character Version, and rows of a Voice Version are never updated.
-- The composite (id, brand_id) foreign keys do not apply when brand_id is NULL (MATCH SIMPLE), so each child also
-- carries a plain foreign key on the parent id to keep Agency-owned rows referentially safe.

CREATE TABLE voices (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint REFERENCES brands (id),
    name       text NOT NULL CHECK (btrim(name) <> ''),
    created_by bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, brand_id)
);
-- Names are unique within one owner (a Brand, or the Agency) ignoring case and surrounding spaces.
CREATE UNIQUE INDEX voices_owner_name_key ON voices (coalesce(brand_id, 0), lower(btrim(name)));
CREATE INDEX voices_brand_id_idx ON voices (brand_id);

CREATE TABLE voice_versions (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id          bigint,
    voice_id          bigint NOT NULL REFERENCES voices (id),
    version           integer NOT NULL CHECK (version > 0),
    language          text NOT NULL CHECK (language ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
    object_key        text NOT NULL,
    original_filename text NOT NULL,
    content_type      text NOT NULL CHECK (content_type IN ('audio/wave', 'audio/mpeg')),
    size_bytes        bigint NOT NULL CHECK (size_bytes > 0),
    sha256            text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    created_by        bigint NOT NULL REFERENCES users (id),
    created_at        timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (voice_id, brand_id) REFERENCES voices (id, brand_id),
    UNIQUE (voice_id, version),
    UNIQUE (id, brand_id)
);
CREATE INDEX voice_versions_brand_id_idx ON voice_versions (brand_id);

CREATE TABLE characters (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint REFERENCES brands (id),
    name       text NOT NULL CHECK (btrim(name) <> ''),
    persona    text NOT NULL DEFAULT '' CHECK (char_length(persona) <= 2000), -- the persona is only this description
    created_by bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, brand_id)
);
CREATE UNIQUE INDEX characters_owner_name_key ON characters (coalesce(brand_id, 0), lower(btrim(name)));
CREATE INDEX characters_brand_id_idx ON characters (brand_id);

CREATE TABLE character_versions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id     bigint,
    character_id bigint NOT NULL REFERENCES characters (id),
    version      integer NOT NULL CHECK (version > 0),
    created_by   bigint NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    locked_by    bigint REFERENCES users (id),
    locked_at    timestamptz,
    CHECK ((locked_by IS NULL) = (locked_at IS NULL)),
    FOREIGN KEY (character_id, brand_id) REFERENCES characters (id, brand_id),
    UNIQUE (character_id, version),
    UNIQUE (id, brand_id)
);
CREATE INDEX character_versions_brand_id_idx ON character_versions (brand_id);

-- The master portrait (one per version) and the angle references.
CREATE TABLE character_images (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id             bigint,
    character_version_id bigint NOT NULL REFERENCES character_versions (id),
    kind                 text NOT NULL CHECK (kind IN ('master', 'angle')),
    object_key           text NOT NULL,
    original_filename    text NOT NULL,
    content_type         text NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg')),
    size_bytes           bigint NOT NULL CHECK (size_bytes > 0),
    sha256               text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    width                integer NOT NULL CHECK (width > 0),
    height               integer NOT NULL CHECK (height > 0),
    created_by           bigint NOT NULL REFERENCES users (id),
    created_at           timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (character_version_id, brand_id) REFERENCES character_versions (id, brand_id)
);
CREATE INDEX character_images_version_idx ON character_images (character_version_id);
CREATE INDEX character_images_brand_id_idx ON character_images (brand_id);
CREATE UNIQUE INDEX character_images_one_master_key ON character_images (character_version_id) WHERE kind = 'master';

-- One row per recorded gate check (Workflow V2 Steps 01-05). The Scene test has one row per Scene tested; a
-- Voice Version check cites the saved Voice Version; every other check cites an evidence file.
CREATE TABLE character_checks (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id             bigint,
    character_version_id bigint NOT NULL REFERENCES character_versions (id),
    check_key            text NOT NULL CHECK (check_key IN ('skin_texture', 'reference_angles', 'scene_test', 'voice_version', 'lip_sync')),
    scene_id             bigint REFERENCES scenes (id),
    voice_version_id     bigint REFERENCES voice_versions (id),
    object_key           text,
    original_filename    text,
    content_type         text CHECK (content_type IN ('image/png', 'image/jpeg', 'video/mp4')),
    size_bytes           bigint CHECK (size_bytes > 0),
    sha256               text CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    recorded_by          bigint NOT NULL REFERENCES users (id),
    recorded_at          timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (character_version_id, brand_id) REFERENCES character_versions (id, brand_id),
    CHECK ((check_key = 'scene_test') = (scene_id IS NOT NULL)),
    CHECK ((check_key = 'voice_version') = (voice_version_id IS NOT NULL)),
    -- Evidence is a file, except for the Voice Version check, where the saved Voice Version itself is the evidence.
    CHECK ((check_key = 'voice_version') = (object_key IS NULL)),
    CHECK ((object_key IS NULL) = (original_filename IS NULL AND content_type IS NULL AND size_bytes IS NULL AND sha256 IS NULL))
);
CREATE INDEX character_checks_version_idx ON character_checks (character_version_id);
CREATE INDEX character_checks_brand_id_idx ON character_checks (brand_id);
CREATE INDEX character_checks_scene_id_idx ON character_checks (scene_id);
CREATE INDEX character_checks_voice_version_id_idx ON character_checks (voice_version_id);
-- Recording a check again replaces it while the version is a draft.
CREATE UNIQUE INDEX character_checks_one_per_key ON character_checks (character_version_id, check_key) WHERE check_key <> 'scene_test';
CREATE UNIQUE INDEX character_checks_one_per_scene ON character_checks (character_version_id, scene_id) WHERE check_key = 'scene_test';

-- +goose Down
DROP TABLE character_checks, character_images, character_versions, characters, voice_versions, voices;
