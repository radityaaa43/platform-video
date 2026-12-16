-- +goose Up
-- The poster of a video Take or Video Version: one JPEG frame the worker extracts when it is produced, kept as an object key.
-- '' is a row made before this column, an audio Take, or an extraction that failed; the API then offers no poster.
ALTER TABLE takes ADD COLUMN poster_uri text NOT NULL DEFAULT '';
ALTER TABLE video_versions ADD COLUMN poster_uri text NOT NULL DEFAULT '';
-- +goose Down
ALTER TABLE video_versions DROP COLUMN poster_uri;
ALTER TABLE takes DROP COLUMN poster_uri;
