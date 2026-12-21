-- +goose Up
-- Spec #180, ticket #201: the Brand Kit holds licensed music. Each track records its licence note and the period
-- [valid_from, valid_until) the licence covers; assembly mixes the newest track valid at the moment it runs.
-- A track is only ever inserted: a changed licence is another track.
-- Data impact: additive (a new empty table). Recovery is the Down section; the stored audio objects it leaves are
-- unreferenced.

CREATE TABLE brand_music_tracks (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id          bigint NOT NULL REFERENCES brands (id),
    object_key        text NOT NULL,
    original_filename text NOT NULL,
    content_type      text NOT NULL CHECK (content_type IN ('audio/wave', 'audio/mpeg')),
    size_bytes        bigint NOT NULL CHECK (size_bytes > 0),
    sha256            text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    license_note      text NOT NULL CHECK (btrim(license_note) <> '' AND char_length(license_note) <= 1000),
    valid_from        timestamptz NOT NULL,
    valid_until       timestamptz NOT NULL,
    created_by        bigint NOT NULL REFERENCES users (id),
    created_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (valid_from < valid_until)
);
-- Assembly asks for the Brand's newest track; the list shows them newest first.
CREATE INDEX brand_music_tracks_brand_id_idx ON brand_music_tracks (brand_id, id DESC);

-- +goose Down
DROP TABLE brand_music_tracks;
