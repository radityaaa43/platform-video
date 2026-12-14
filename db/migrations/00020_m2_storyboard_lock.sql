-- +goose Up
-- M2 step 4: lock a Storyboard Version and fork Shots. A locked version (locked_at set, with the Editor who locked
-- it) is immutable. A Shot used by a locked version is never edited: a change to its creative specification creates
-- a new Shot whose parent_shot_id names the original. The lock gate checks the Approved Claims a Shot cites in
-- shot_claims (migration 00019).

ALTER TABLE storyboard_versions
    ADD COLUMN locked_at timestamptz,
    ADD COLUMN locked_by bigint REFERENCES users (id),
    ADD CONSTRAINT storyboard_versions_locked_check CHECK ((locked_at IS NULL) = (locked_by IS NULL));

ALTER TABLE shots
    ADD COLUMN parent_shot_id bigint,
    ADD FOREIGN KEY (parent_shot_id, brand_id) REFERENCES shots (id, brand_id);
CREATE INDEX shots_parent_shot_idx ON shots (parent_shot_id);

-- +goose Down
ALTER TABLE shots DROP COLUMN parent_shot_id;
ALTER TABLE storyboard_versions DROP COLUMN locked_by, DROP COLUMN locked_at;
