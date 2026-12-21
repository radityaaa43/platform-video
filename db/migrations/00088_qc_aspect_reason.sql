-- +goose Up
-- Spec #180, ticket #193: Automated QC on Claude vision gives a reason with each aspect's PASS or FAIL, so the Editor
-- knows what to regenerate. A QC Reviewer's aspects keep '' (their notes stay on the review).
-- Data impact: additive (a column with a constant default, no table rewrite, no backfill). Recovery is the Down section,
-- which drops the column and its values.

ALTER TABLE take_review_aspects ADD COLUMN reason text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 500);
ALTER TABLE video_version_review_aspects ADD COLUMN reason text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 500);

-- +goose Down
ALTER TABLE video_version_review_aspects DROP COLUMN reason;
ALTER TABLE take_review_aspects DROP COLUMN reason;
