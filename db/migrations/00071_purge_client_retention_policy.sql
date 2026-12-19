-- +goose Up
-- Purge: a Client's Retention Policy is its contract end date and the months to keep media afterwards (ADR 0007). Both are optional
-- and can be cleared; whether a Brand is eligible for a Purge is computed on read, never stored here.
-- Data impact: additive only (two nullable columns); recovery is the Down section.
ALTER TABLE clients
    ADD COLUMN contract_end_date date,
    ADD COLUMN retention_months integer CHECK (retention_months > 0);

-- +goose Down
ALTER TABLE clients DROP COLUMN retention_months, DROP COLUMN contract_end_date;
