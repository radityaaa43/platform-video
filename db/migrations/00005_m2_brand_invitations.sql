-- +goose Up
-- M2 step 1: an Invitation grants one Brand Assignment (Brand + role). Brand and role are both set or both
-- empty: only the bootstrap Agency Admin Invitation has neither (ADR 0008).

ALTER TABLE invitations
    ADD COLUMN brand_id bigint REFERENCES brands (id),
    ADD COLUMN role     text CHECK (role IN ('account_manager', 'editor', 'qc_reviewer', 'publisher', 'brand_approver', 'client_viewer')),
    ADD CONSTRAINT invitations_brand_and_role CHECK ((brand_id IS NULL) = (role IS NULL));
CREATE INDEX invitations_brand_id_idx ON invitations (brand_id);

-- +goose Down
DROP INDEX invitations_brand_id_idx;
ALTER TABLE invitations DROP COLUMN role, DROP COLUMN brand_id;
