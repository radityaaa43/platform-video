-- +goose Up
-- Spec #180, ticket #199: assembly writes an SRT next to the WebVTT, from the same cues, for channels that take SRT.
-- srt_uri is its object key; an empty string means no SRT (an External Finish, or a Video Version assembled before).
-- Data impact: additive (a column with a constant default, no table rewrite, no backfill). Recovery is the Down section;
-- the stored SRT objects it leaves are unreferenced and the Purge no longer finds them.

ALTER TABLE video_versions ADD COLUMN srt_uri text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE video_versions DROP COLUMN srt_uri;
