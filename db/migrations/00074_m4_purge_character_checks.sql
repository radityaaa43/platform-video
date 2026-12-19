-- +goose Up
-- M4: Brand Purge (ADR-0007, amended 19 December 2026). The evidence file of a Character Gate check is media too, so a Brand Purge
-- deletes it and the row carries the same Purge state as the other media rows (see 00072). The row, its object key and checksum stay.
-- Data impact: additive (columns with a constant default, no table rewrite); recovery is the Down section.

ALTER TABLE character_checks
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT character_checks_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX character_checks_purged_by_idx ON character_checks (purged_by);

-- +goose Down
ALTER TABLE character_checks DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
