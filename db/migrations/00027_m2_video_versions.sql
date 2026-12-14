-- +goose Up
-- M2 step 6: auto-assembly. A Video Version is the video FFmpeg assembles from the Selected Takes of one locked Storyboard
-- Version (Workflow V2 Step 11). It is only ever inserted, never updated, so what was reviewed never changes: a changed
-- Selected Take makes the next version of the same Storyboard Version (version 1, 2, ...). selection_key names the Selected
-- Takes it was made from ("shot:take,..." in storyboard order), so a repeated job finds its work done. The checksum is the
-- SHA-256 of the MP4; the manifest (Selected Takes, audio, subtitles, actual durations) is stored with it.

CREATE TABLE video_versions (
    id                    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id              bigint NOT NULL,
    storyboard_version_id bigint NOT NULL,
    version               integer NOT NULL CHECK (version > 0),
    selection_key         text NOT NULL,
    uri                   text NOT NULL,
    subtitles_uri         text NOT NULL,
    checksum              text NOT NULL,
    size_bytes            bigint NOT NULL CHECK (size_bytes > 0),
    duration_ms           bigint NOT NULL CHECK (duration_ms > 0),
    manifest              jsonb NOT NULL,
    created_at            timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (storyboard_version_id, brand_id) REFERENCES storyboard_versions (id, brand_id),
    UNIQUE (storyboard_version_id, version),
    UNIQUE (id, brand_id)
);
CREATE INDEX video_versions_brand_id_idx ON video_versions (brand_id);

-- Why the last assembly of a Storyboard Version gave up, kept so the page can say so instead of assembling for ever. It
-- holds a code and the Take at fault, never a path or FFmpeg's output. selection_key says which Selected Takes failed:
-- a changed Selected Take makes the row stale. An Editor's retry deletes it.
CREATE TABLE video_assembly_failures (
    storyboard_version_id bigint PRIMARY KEY,
    brand_id              bigint NOT NULL,
    selection_key         text NOT NULL,
    code                  text NOT NULL CHECK (code IN ('unreadable_take', 'encode_failed', 'timeout', 'unexpected')),
    take_id               bigint,
    failed_at             timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (storyboard_version_id, brand_id) REFERENCES storyboard_versions (id, brand_id)
);
CREATE INDEX video_assembly_failures_brand_id_idx ON video_assembly_failures (brand_id);

-- +goose Down
DROP TABLE video_assembly_failures, video_versions;
