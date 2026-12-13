-- +goose Up
-- M2 step 1: Products and SKUs. Every Brand-owned table carries brand_id so each query is scoped by it
-- directly (ADR 0008).

CREATE TABLE products (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint NOT NULL REFERENCES brands (id),
    name       text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, brand_id) -- lets a SKU reference its Product and Brand together
);
-- Names are unique in a Brand ignoring case and surrounding spaces; the app stores them trimmed.
CREATE UNIQUE INDEX products_brand_name_key ON products (brand_id, lower(btrim(name)));

CREATE TABLE skus (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint NOT NULL,
    product_id bigint NOT NULL,
    name       text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- A SKU's brand_id can never differ from its Product's.
    FOREIGN KEY (product_id, brand_id) REFERENCES products (id, brand_id)
);
CREATE UNIQUE INDEX skus_product_name_key ON skus (product_id, lower(btrim(name)));
CREATE INDEX skus_brand_id_idx ON skus (brand_id);

-- +goose Down
DROP TABLE skus, products;
