-- +goose Up
-- M2 steps 2-4: the Brand Mandate (ADR 0011, ADR 0012). Every change inserts a new version; rows are only ever
-- inserted, so an earlier version never changes and a decision can name the version it followed.
CREATE TABLE brand_mandate_versions (
    id                              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id                        bigint NOT NULL REFERENCES brands (id),
    version                         integer NOT NULL CHECK (version >= 1),
    -- One switch for Brand Approval and human QC together (ADR 0011).
    approval_and_qc_required        boolean NOT NULL,
    approval_policy                 text NOT NULL CHECK (approval_policy IN ('any', 'all')),
    segregation_of_duties           boolean NOT NULL,
    auto_publication                boolean NOT NULL,
    -- Generation Limit per step type: attempts per Shot, failed ones included.
    stills_min                      smallint NOT NULL CHECK (stills_min BETWEEN 1 AND 10),
    stills_max                      smallint NOT NULL CHECK (stills_max BETWEEN 1 AND 10),
    talking_takes_limit             smallint NOT NULL CHECK (talking_takes_limit BETWEEN 1 AND 10),
    action_correction_rounds_limit  smallint NOT NULL CHECK (action_correction_rounds_limit BETWEEN 1 AND 10),
    created_by                      bigint REFERENCES users (id), -- null for the default version a new Brand starts with
    created_at                      timestamptz NOT NULL DEFAULT now(),
    CHECK (stills_min <= stills_max),
    UNIQUE (brand_id, version)
);

-- The people a version authorizes as Brand Approvers and Publishers. Each held that Brand role when it was written.
CREATE TABLE brand_mandate_authorized (
    mandate_id bigint NOT NULL REFERENCES brand_mandate_versions (id),
    user_id    bigint NOT NULL REFERENCES users (id),
    role       text NOT NULL CHECK (role IN ('brand_approver', 'publisher')),
    PRIMARY KEY (mandate_id, role, user_id)
);
CREATE INDEX brand_mandate_authorized_user_id_idx ON brand_mandate_authorized (user_id);

-- Brands that exist already start at the default mandate too: Approval and human QC required, ANY, Segregation of
-- Duties off, Auto Publication off, 2-4 stills, 2 talking Takes, 2 action-correction rounds. New Brands get it in
-- the transaction that creates them.
INSERT INTO brand_mandate_versions (brand_id, version, approval_and_qc_required, approval_policy, segregation_of_duties,
                                    auto_publication, stills_min, stills_max, talking_takes_limit, action_correction_rounds_limit)
SELECT id, 1, true, 'any', false, false, 2, 4, 2, 2 FROM brands;

-- +goose Down
DROP TABLE brand_mandate_authorized, brand_mandate_versions;
