-- +goose Up
-- M2 step 1: Brands, Brand Assignments, Brand-scoped audit events and unique names (ADR 0008).

-- Names are unique ignoring case and surrounding spaces; the app stores them trimmed.
CREATE UNIQUE INDEX clients_name_key ON clients (lower(btrim(name)));

CREATE TABLE brands (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id  bigint NOT NULL REFERENCES clients (id),
    name       text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX brands_client_name_key ON brands (client_id, lower(btrim(name)));

-- A Brand Assignment is the only basis for access to a Brand's material.
CREATE TABLE brand_assignments (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id),
    brand_id   bigint NOT NULL REFERENCES brands (id),
    role       text NOT NULL CHECK (role IN ('account_manager', 'editor', 'qc_reviewer', 'publisher', 'brand_approver', 'client_viewer')),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, brand_id, role)
);
CREATE INDEX brand_assignments_brand_id_idx ON brand_assignments (brand_id);

ALTER TABLE audit_events ADD COLUMN brand_id bigint REFERENCES brands (id);
CREATE INDEX audit_events_brand_id_idx ON audit_events (brand_id);

-- +goose Down
ALTER TABLE audit_events DROP COLUMN brand_id;
DROP TABLE brand_assignments, brands;
DROP INDEX clients_name_key;
