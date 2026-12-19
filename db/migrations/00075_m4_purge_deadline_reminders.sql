-- +goose Up
-- M4 Purge 4 (#170): the Purge Deadline reminder is a notification to an Agency Admin about a Video Version, in a stage (day_5 or
-- overdue). A person is told once per Video Version and stage: the unique index lets the sweep run again without telling twice.
-- Data impact: additive (two nullable columns, one foreign key, two indexes); the Shot columns become nullable and the kind CHECK is rebuilt so each
-- kind keeps its columns complete. The table is small, so the rebuild locks it only briefly.
-- Recovery is the Down section, which deletes the reminders.
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ALTER COLUMN shot_id DROP NOT NULL, ALTER COLUMN version_id DROP NOT NULL, ALTER COLUMN step DROP NOT NULL;
ALTER TABLE notifications ADD COLUMN video_version_id bigint, ADD COLUMN stage text CHECK (stage IN ('day_5', 'overdue'));
ALTER TABLE notifications ADD FOREIGN KEY (video_version_id, brand_id) REFERENCES video_versions (id, brand_id);
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (
    kind = 'generation_limit_reached' AND shot_id IS NOT NULL AND version_id IS NOT NULL AND step IS NOT NULL AND video_version_id IS NULL AND stage IS NULL
    OR kind = 'purge_deadline' AND video_version_id IS NOT NULL AND stage IS NOT NULL AND shot_id IS NULL AND version_id IS NULL AND step IS NULL);
CREATE UNIQUE INDEX notifications_purge_deadline_key ON notifications (user_id, video_version_id, stage) WHERE kind = 'purge_deadline';
CREATE INDEX notifications_video_version_idx ON notifications (video_version_id);

-- +goose Down
DELETE FROM notifications WHERE kind = 'purge_deadline';
DROP INDEX notifications_video_version_idx, notifications_purge_deadline_key;
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications DROP COLUMN video_version_id, DROP COLUMN stage;
ALTER TABLE notifications ALTER COLUMN shot_id SET NOT NULL, ALTER COLUMN version_id SET NOT NULL, ALTER COLUMN step SET NOT NULL;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('generation_limit_reached'));
