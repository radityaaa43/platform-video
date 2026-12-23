-- +goose Up
-- Spec #248, ticket #261: an Account Manager who invites a Brand Approver or Publisher may also choose to select them in the
-- Brand Mandate. The choice waits on the Invitation; accepting it adds the person as a new mandate version by the inviter.
-- Data impact: an additive column; every existing Invitation keeps selecting nobody. Recovery is the Down section, which
-- forgets the choice of pending Invitations and leaves the mandate versions already made.

ALTER TABLE invitations
    ADD COLUMN select_in_mandate boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT invitations_select_in_mandate_check CHECK (NOT select_in_mandate OR COALESCE(role, '') IN ('brand_approver', 'publisher'));

-- +goose Down
ALTER TABLE invitations DROP COLUMN select_in_mandate;
