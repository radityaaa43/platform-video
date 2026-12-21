-- +goose Up
-- Spec #180, ticket #188: a Shot gains the Product State of its SKU (closed, open or in use), part of its creative
-- specification, so changing it forks a used Shot; NULL means none, and the keyframe prompt then names no state.
-- Data impact: additive (a nullable column, no table rewrite, no backfill). Recovery is the Down section, which drops
-- the column and its values.

ALTER TABLE shots ADD COLUMN product_state text CHECK (product_state IN ('closed', 'open', 'in_use'));

-- +goose Down
ALTER TABLE shots DROP COLUMN product_state;
