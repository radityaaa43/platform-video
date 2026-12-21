-- +goose Up
-- ADR-0016: the Selected Take belongs to one Storyboard Version and Shot, so a new selection on a shared Shot re-assembles
-- only that version. The foreign key to storyboard_shots says the version lists the Shot; the PASS foreign key stays.
-- Data impact: each Shot's one row is copied to every locked Storyboard Version that lists the Shot, then removed. Takes
-- exist only after a lock, so no selection is lost. No assembly is queued: River jobs are not touched.
-- Recovery is the Down section, which keeps each Shot's latest selection.
ALTER TABLE selected_takes DROP CONSTRAINT selected_takes_pkey, ADD COLUMN storyboard_version_id bigint;

INSERT INTO selected_takes (storyboard_version_id, shot_id, brand_id, take_id, review_result, selected_by, selected_at)
SELECT ss.storyboard_version_id, st.shot_id, st.brand_id, st.take_id, st.review_result, st.selected_by, st.selected_at
FROM selected_takes st
JOIN storyboard_shots ss ON ss.shot_id = st.shot_id AND ss.brand_id = st.brand_id
JOIN storyboard_versions v ON v.id = ss.storyboard_version_id AND v.locked_at IS NOT NULL;

DELETE FROM selected_takes WHERE storyboard_version_id IS NULL;

ALTER TABLE selected_takes
    ALTER COLUMN storyboard_version_id SET NOT NULL,
    ADD PRIMARY KEY (storyboard_version_id, shot_id),
    ADD CONSTRAINT selected_takes_storyboard_shot_fkey FOREIGN KEY (storyboard_version_id, shot_id) REFERENCES storyboard_shots (storyboard_version_id, shot_id);
CREATE INDEX selected_takes_shot_id_idx ON selected_takes (shot_id);

-- +goose Down
DELETE FROM selected_takes a USING selected_takes b
WHERE a.shot_id = b.shot_id AND (a.selected_at, a.storyboard_version_id) < (b.selected_at, b.storyboard_version_id);
DROP INDEX selected_takes_shot_id_idx;
ALTER TABLE selected_takes DROP CONSTRAINT selected_takes_pkey, DROP COLUMN storyboard_version_id;
ALTER TABLE selected_takes ADD PRIMARY KEY (shot_id);
