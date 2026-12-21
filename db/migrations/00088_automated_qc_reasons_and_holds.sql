-- +goose Up
-- Spec #180, ticket #193: Automated QC on Claude vision.
-- 1. It gives a reason with each aspect's PASS or FAIL, so the Editor knows what to regenerate. A QC Reviewer's aspects
--    keep '' (their notes stay on the review).
-- 2. An aspect it cannot verify from what it receives (sound, for example) gets no verdict. When nothing it saw failed,
--    the Take or Video Version stays unreviewed and waits for a QC Reviewer, even under a waived Brand Mandate. A hold
--    records which aspects need that person, so the Editor sees why it waits; the QC Reviewer's review supersedes it.
-- Data impact: additive (two columns with a constant default, no table rewrite, no backfill; one new empty table).
-- Recovery is the Down section, which drops them and their values.

ALTER TABLE take_review_aspects ADD COLUMN reason text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 500);
ALTER TABLE video_version_review_aspects ADD COLUMN reason text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 500);

CREATE TABLE automated_qc_holds (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id           bigint NOT NULL,
    take_id            bigint,
    video_version_id   bigint,
    aspects            text[] NOT NULL CHECK (cardinality(aspects) > 0),
    mandate_version_id bigint NOT NULL REFERENCES brand_mandate_versions (id),
    created_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (take_id, brand_id) REFERENCES takes (id, brand_id),
    FOREIGN KEY (video_version_id, brand_id) REFERENCES video_versions (id, brand_id),
    CHECK ((take_id IS NULL) <> (video_version_id IS NULL)),
    UNIQUE (take_id),
    UNIQUE (video_version_id)
);
CREATE INDEX automated_qc_holds_brand_id_idx ON automated_qc_holds (brand_id);
CREATE INDEX automated_qc_holds_mandate_version_id_idx ON automated_qc_holds (mandate_version_id);

-- +goose Down
DROP TABLE automated_qc_holds;
ALTER TABLE video_version_review_aspects DROP COLUMN reason;
ALTER TABLE take_review_aspects DROP COLUMN reason;
