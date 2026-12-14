-- +goose Up
-- M2 steps 2-4: Take QC and the Selected Take. A Take Review is one immutable QC decision of one Take: who made it
-- (a QC Reviewer, kind 'human'; Automated QC, ADR-0011, is the other kind), the Brand Mandate version in force, and a
-- PASS/FAIL per critical aspect. One FAIL makes the whole review FAIL, which holds the Shot. A Shot has at most one
-- Selected Take; it belongs to the Shot, so every Variant that lists a shared Shot reuses it.

ALTER TABLE takes
    ADD CONSTRAINT takes_id_brand_id_key UNIQUE (id, brand_id),
    ADD CONSTRAINT takes_id_shot_id_key UNIQUE (id, shot_id);

CREATE TABLE take_reviews (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    take_id            bigint NOT NULL,
    brand_id           bigint NOT NULL,
    kind               text NOT NULL CHECK (kind IN ('human', 'automated')),
    result             text NOT NULL CHECK (result IN ('PASS', 'FAIL')),
    reviewer_id        bigint REFERENCES users (id),
    mandate_version_id bigint NOT NULL REFERENCES brand_mandate_versions (id),
    notes              text NOT NULL DEFAULT '' CHECK (char_length(notes) <= 1000),
    created_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (take_id, brand_id) REFERENCES takes (id, brand_id),
    CHECK ((kind = 'human') = (reviewer_id IS NOT NULL)),
    UNIQUE (take_id), -- a Take is reviewed once; a changed mind is a new Take
    UNIQUE (take_id, result)
);
CREATE INDEX take_reviews_brand_id_idx ON take_reviews (brand_id);
CREATE INDEX take_reviews_reviewer_id_idx ON take_reviews (reviewer_id);
CREATE INDEX take_reviews_mandate_version_id_idx ON take_reviews (mandate_version_id);

CREATE TABLE take_review_aspects (
    review_id bigint NOT NULL REFERENCES take_reviews (id),
    aspect    text NOT NULL CHECK (aspect IN ('identity', 'anatomy', 'contact', 'sku_colour_logo', 'claims', 'rights', 'lip_sync')),
    result    text NOT NULL CHECK (result IN ('PASS', 'FAIL')),
    PRIMARY KEY (review_id, aspect)
);

CREATE TABLE selected_takes (
    shot_id       bigint PRIMARY KEY,
    brand_id      bigint NOT NULL,
    take_id       bigint NOT NULL,
    -- Always PASS: the foreign key to the review refuses a Take that failed or was never reviewed.
    review_result text NOT NULL DEFAULT 'PASS' CHECK (review_result = 'PASS'),
    selected_by   bigint NOT NULL REFERENCES users (id),
    selected_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (shot_id, brand_id) REFERENCES shots (id, brand_id),
    FOREIGN KEY (take_id, shot_id) REFERENCES takes (id, shot_id),
    FOREIGN KEY (take_id, review_result) REFERENCES take_reviews (take_id, result)
);
CREATE INDEX selected_takes_brand_id_idx ON selected_takes (brand_id);
CREATE INDEX selected_takes_take_id_idx ON selected_takes (take_id);
CREATE INDEX selected_takes_selected_by_idx ON selected_takes (selected_by);

-- +goose Down
DROP TABLE selected_takes, take_review_aspects, take_reviews;
ALTER TABLE takes DROP CONSTRAINT takes_id_shot_id_key, DROP CONSTRAINT takes_id_brand_id_key;
