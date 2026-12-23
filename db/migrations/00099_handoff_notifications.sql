-- +goose Up
-- Ticket #253: a notification at each handoff from one person to the next. Each new kind names the one thing it is about: a Take that failed
-- QC (with the Shot and the Storyboard Version whose page shows it), a Video Version that failed Final Video QC, a Publication Package
-- version, or a Publication Intent. The unique index is what tells a person once per event, however often a job is retried.
-- Data impact: additive (three nullable columns, three foreign keys, four indexes); the kind CHECK is rebuilt. The table is small, so the
-- rebuild locks it only briefly.
-- Recovery is the Down section, which deletes the handoff notifications.
ALTER TABLE notifications
    ADD COLUMN take_id bigint,
    ADD COLUMN package_version_id bigint,
    ADD COLUMN intent_id bigint,
    ADD FOREIGN KEY (take_id, brand_id) REFERENCES takes (id, brand_id),
    ADD FOREIGN KEY (package_version_id, brand_id) REFERENCES publication_package_versions (id, brand_id),
    ADD FOREIGN KEY (intent_id, brand_id) REFERENCES publication_intents (id, brand_id),
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (CASE
        WHEN kind = 'generation_limit_reached' THEN num_nonnulls(shot_id, version_id, step) = 3 AND num_nonnulls(video_version_id, stage, take_id, package_version_id, intent_id) = 0
        WHEN kind = 'purge_deadline' THEN num_nonnulls(video_version_id, stage) = 2 AND num_nonnulls(shot_id, version_id, step, take_id, package_version_id, intent_id) = 0
        WHEN kind = 'take_failed' THEN num_nonnulls(take_id, shot_id, version_id) = 3 AND num_nonnulls(step, video_version_id, stage, package_version_id, intent_id) = 0
        WHEN kind = 'video_failed' THEN video_version_id IS NOT NULL AND num_nonnulls(shot_id, version_id, step, stage, take_id, package_version_id, intent_id) = 0
        WHEN kind IN ('package_to_decide', 'revision_requested', 'package_to_schedule') THEN package_version_id IS NOT NULL AND num_nonnulls(shot_id, version_id, step, video_version_id, stage, take_id, intent_id) = 0
        WHEN kind IN ('publication_hold', 'manual_upload', 'takedown_task') THEN intent_id IS NOT NULL AND num_nonnulls(shot_id, version_id, step, video_version_id, stage, take_id, package_version_id) = 0
        ELSE false END);
CREATE UNIQUE INDEX notifications_handoff_key ON notifications (user_id, kind, COALESCE(take_id, video_version_id, package_version_id, intent_id))
    WHERE kind NOT IN ('generation_limit_reached', 'purge_deadline');
CREATE INDEX notifications_take_idx ON notifications (take_id);
CREATE INDEX notifications_package_version_idx ON notifications (package_version_id);
CREATE INDEX notifications_intent_idx ON notifications (intent_id);

-- +goose Down
DELETE FROM notifications WHERE kind NOT IN ('generation_limit_reached', 'purge_deadline');
DROP INDEX notifications_handoff_key, notifications_take_idx, notifications_package_version_idx, notifications_intent_idx;
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    DROP COLUMN take_id, DROP COLUMN package_version_id, DROP COLUMN intent_id,
    ADD CONSTRAINT notifications_kind_check CHECK (
        kind = 'generation_limit_reached' AND shot_id IS NOT NULL AND version_id IS NOT NULL AND step IS NOT NULL AND video_version_id IS NULL AND stage IS NULL
        OR kind = 'purge_deadline' AND video_version_id IS NOT NULL AND stage IS NOT NULL AND shot_id IS NULL AND version_id IS NULL AND step IS NULL);
