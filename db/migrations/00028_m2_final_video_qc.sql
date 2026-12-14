-- +goose Up
-- M2 step 4: Final Video QC and External Finish. An External Finish is a Video Version an Editor finished outside the
-- platform: a row of video_versions with origin 'external', numbered with the assembled ones, never updated, and never
-- assumed to match its base Storyboard Version (its manifest holds what was declared and what the file measured, not the
-- base's Selected Takes). Its declared extra assets and Approved Claims live in the manifest, so the claims can be found
-- with manifest->'claims' @> '[{"id": 5}]' when a Claim is revoked. An assembled version has no uploader; an external one always has.
--
-- A Video Version Review is one immutable Final Video QC decision of one Video Version, like a Take Review: who made it
-- (a QC Reviewer, kind 'human'; Automated QC, ADR-0011, is the other kind), the Brand Mandate version in force and a
-- PASS/FAIL per critical aspect. One FAIL makes the whole review FAIL and the Video Version not packageable; only a
-- PASS makes it packageable. A Video Version is reviewed once; a changed mind is a new Video Version.

ALTER TABLE video_versions
    ADD COLUMN origin     text NOT NULL DEFAULT 'assembled' CHECK (origin IN ('assembled', 'external')),
    ADD COLUMN created_by bigint REFERENCES users (id),
    ADD CONSTRAINT video_versions_origin_created_by_check CHECK ((origin = 'external') = (created_by IS NOT NULL));
CREATE INDEX video_versions_created_by_idx ON video_versions (created_by);

CREATE TABLE video_version_reviews (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    video_version_id   bigint NOT NULL,
    brand_id           bigint NOT NULL,
    kind               text NOT NULL CHECK (kind IN ('human', 'automated')),
    result             text NOT NULL CHECK (result IN ('PASS', 'FAIL')),
    reviewer_id        bigint REFERENCES users (id),
    mandate_version_id bigint NOT NULL REFERENCES brand_mandate_versions (id),
    notes              text NOT NULL DEFAULT '' CHECK (char_length(notes) <= 1000),
    created_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (video_version_id, brand_id) REFERENCES video_versions (id, brand_id),
    CHECK ((kind = 'human') = (reviewer_id IS NOT NULL)),
    UNIQUE (video_version_id)
);
CREATE INDEX video_version_reviews_brand_id_idx ON video_version_reviews (brand_id);
CREATE INDEX video_version_reviews_reviewer_id_idx ON video_version_reviews (reviewer_id);
CREATE INDEX video_version_reviews_mandate_version_id_idx ON video_version_reviews (mandate_version_id);

CREATE TABLE video_version_review_aspects (
    review_id bigint NOT NULL REFERENCES video_version_reviews (id),
    aspect    text NOT NULL CHECK (aspect IN ('continuity', 'audio', 'subtitles', 'cta', 'ai_disclosure', 'claims', 'export_spec')),
    result    text NOT NULL CHECK (result IN ('PASS', 'FAIL')),
    PRIMARY KEY (review_id, aspect)
);

-- +goose Down
DROP TABLE video_version_review_aspects, video_version_reviews;
ALTER TABLE video_versions DROP CONSTRAINT video_versions_origin_created_by_check, DROP COLUMN created_by, DROP COLUMN origin;
