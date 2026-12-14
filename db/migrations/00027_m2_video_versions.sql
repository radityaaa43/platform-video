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

-- +goose Down
DROP TABLE video_versions;
