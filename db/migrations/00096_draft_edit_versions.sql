-- +goose Up
-- Spec #248, ticket #259: a draft Shot edit or reorder names the version it was based on, so a stale one is refused with
-- 409 instead of overwriting another person's work. shots.version counts the saves of a Shot, which several drafts may
-- share; storyboard_versions.order_version counts the changes to which Shots a draft lists and in what order.
-- Data impact: additive (constant defaults, no table rewrite, no backfill). Recovery is the Down section, which drops the
-- counters only.

ALTER TABLE shots ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE storyboard_versions ADD COLUMN order_version integer NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE storyboard_versions DROP COLUMN order_version;
ALTER TABLE shots DROP COLUMN version;
