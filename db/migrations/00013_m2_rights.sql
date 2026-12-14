-- +goose Up
-- M2 step 2: Approved Claims and Usage Grants. Every Brand-owned table carries brand_id so each query is
-- scoped by it directly (ADR 0008).

-- A SKU's scope row names a SKU of the same Brand through skus (id, brand_id), unique since migration 00008.

-- An Approved Claim is the identity; its text, sources, scope and period live in immutable versions.
CREATE TABLE approved_claims (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint NOT NULL REFERENCES brands (id),
    created_by bigint NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    revoked_by bigint REFERENCES users (id),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL)),
    UNIQUE (id, brand_id)
);
CREATE INDEX approved_claims_brand_id_idx ON approved_claims (brand_id);

CREATE TABLE approved_claim_versions (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id    bigint NOT NULL,
    claim_id    bigint NOT NULL,
    version     integer NOT NULL CHECK (version > 0),
    text        text NOT NULL CHECK (btrim(text) <> ''),
    sources     text[] NOT NULL CHECK (cardinality(sources) > 0),
    scope_kind  text NOT NULL CHECK (scope_kind IN ('brand', 'products', 'skus')),
    valid_from  timestamptz NOT NULL,
    valid_until timestamptz NOT NULL,
    created_by  bigint NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (valid_from < valid_until),
    UNIQUE (claim_id, version),
    UNIQUE (id, brand_id),
    FOREIGN KEY (claim_id, brand_id) REFERENCES approved_claims (id, brand_id)
);
CREATE INDEX approved_claim_versions_brand_id_idx ON approved_claim_versions (brand_id);

-- The Products or SKUs a version covers; a Brand-wide version has none. The composite keys keep every row in the
-- version's own Brand.
CREATE TABLE approved_claim_scope_items (
    version_id bigint NOT NULL,
    brand_id   bigint NOT NULL,
    product_id bigint,
    sku_id     bigint,
    CHECK (num_nonnulls(product_id, sku_id) = 1),
    UNIQUE NULLS NOT DISTINCT (version_id, product_id, sku_id),
    FOREIGN KEY (version_id, brand_id) REFERENCES approved_claim_versions (id, brand_id),
    FOREIGN KEY (product_id, brand_id) REFERENCES products (id, brand_id),
    FOREIGN KEY (sku_id, brand_id) REFERENCES skus (id, brand_id)
);
CREATE INDEX approved_claim_scope_items_brand_id_idx ON approved_claim_scope_items (brand_id);

-- A permission for a Brand to use an Agency-owned Character (its face) or Voice. asset_id has no foreign key
-- yet: Characters and Voices are built in the Library ticket. A Character grant and a Voice grant are separate
-- rows, so each is revoked on its own.
CREATE TABLE usage_grants (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id    bigint NOT NULL REFERENCES brands (id),
    asset_kind  text NOT NULL CHECK (asset_kind IN ('character', 'voice')),
    asset_id    bigint NOT NULL CHECK (asset_id > 0),
    scope       text NOT NULL CHECK (btrim(scope) <> ''),
    valid_from  timestamptz NOT NULL,
    valid_until timestamptz NOT NULL,
    created_by  bigint NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    revoked_at  timestamptz,
    revoked_by  bigint REFERENCES users (id),
    CHECK (valid_from < valid_until),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL))
);
CREATE INDEX usage_grants_brand_id_idx ON usage_grants (brand_id);

-- +goose Down
DROP TABLE usage_grants, approved_claim_scope_items, approved_claim_versions, approved_claims;
