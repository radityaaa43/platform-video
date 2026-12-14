-- +goose Up
-- M2 step 2: a Brand's Scene library. A Scene is a named place (a kitchen, a podcast set); each image it is given
-- is one immutable Scene version. Version rows are only ever inserted, so an earlier version never changes.
-- Shots will reference a version, which is where the usage count will come from.

CREATE TABLE scenes (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint NOT NULL REFERENCES brands (id),
    name       text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, brand_id) -- lets a version reference its Scene and Brand together
);
-- Names are unique in a Brand ignoring case and surrounding spaces; the app stores them trimmed.
CREATE UNIQUE INDEX scenes_brand_name_key ON scenes (brand_id, lower(btrim(name)));

CREATE TABLE scene_versions (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id          bigint NOT NULL,
    scene_id          bigint NOT NULL,
    version           integer NOT NULL CHECK (version > 0),
    object_key        text NOT NULL,
    original_filename text NOT NULL,
    content_type      text NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg')),
    size_bytes        bigint NOT NULL CHECK (size_bytes > 0),
    sha256            text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    width             integer NOT NULL CHECK (width > 0),
    height            integer NOT NULL CHECK (height > 0),
    created_by        bigint NOT NULL REFERENCES users (id),
    created_at        timestamptz NOT NULL DEFAULT now(),
    -- A version's brand_id can never differ from its Scene's.
    FOREIGN KEY (scene_id, brand_id) REFERENCES scenes (id, brand_id),
    UNIQUE (scene_id, version)
);
CREATE INDEX scene_versions_brand_id_idx ON scene_versions (brand_id);

-- +goose Down
DROP TABLE scene_versions, scenes;
