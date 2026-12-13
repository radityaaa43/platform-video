-- +goose Up
-- M2 step 1: a SKU's Product Reference Pack. Each import is one immutable version of a file; the bytes live
-- in object storage under object_key. Rows are only ever inserted, so an earlier version never changes.

-- Lets a reference file reference its SKU and Brand together, so its brand_id can never differ from the SKU's.
ALTER TABLE skus ADD CONSTRAINT skus_id_brand_id_key UNIQUE (id, brand_id);

CREATE TABLE reference_files (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id          bigint NOT NULL,
    sku_id            bigint NOT NULL,
    version           integer NOT NULL CHECK (version > 0),
    kind              text NOT NULL CHECK (kind IN ('image', 'video')),
    object_key        text NOT NULL,
    original_filename text NOT NULL,
    content_type      text NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg', 'video/mp4')),
    size_bytes        bigint NOT NULL CHECK (size_bytes > 0),
    sha256            text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    width             integer NOT NULL CHECK (width > 0),
    height            integer NOT NULL CHECK (height > 0),
    duration_ms       integer CHECK (duration_ms > 0), -- videos only
    imported_by       bigint NOT NULL REFERENCES users (id),
    imported_at       timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (sku_id, brand_id) REFERENCES skus (id, brand_id),
    UNIQUE (sku_id, version),
    CHECK ((kind = 'video') = (duration_ms IS NOT NULL))
);
CREATE INDEX reference_files_brand_id_idx ON reference_files (brand_id);

-- +goose Down
DROP TABLE reference_files;
ALTER TABLE skus DROP CONSTRAINT skus_id_brand_id_key;
