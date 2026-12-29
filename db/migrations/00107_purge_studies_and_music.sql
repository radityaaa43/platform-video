-- +goose Up
-- Ticket #309 (ADR-0007): a Brand Purge also deletes Character Study files, trait reference photos and music tracks. The rows
-- stay and carry the same Purge state as the other media rows.
-- Data impact: additive (columns with a constant default, no table rewrite, and a function); recovery is the Down section.

ALTER TABLE character_studies
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT character_studies_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX character_studies_purged_by_idx ON character_studies (purged_by);

ALTER TABLE brand_music_tracks
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT brand_music_tracks_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX brand_music_tracks_purged_by_idx ON brand_music_tracks (purged_by);

-- The object keys a Study owns: its own file, the reference photo its trait extraction read, and the speech its lip-sync
-- clip is made from, which no row records (production.studyAudioKey names it).
-- +goose StatementBegin
CREATE FUNCTION character_study_keys(study_id bigint) RETURNS text[] LANGUAGE sql STABLE AS $$
    SELECT array_remove(ARRAY[
        s.object_key,
        jsonb_path_query_first(j.input, '$.references[*] ? (@.kind == "reference_photo").key') #>> '{}',
        CASE WHEN NOT EXISTS (SELECT 1 FROM render_jobs v WHERE v.id = (j.input->>'voice_job_id')::bigint AND v.status IN ('failed', 'cancelled'))
            THEN 'brands/' || s.brand_id || '/characters/study-audio-' || (j.input->>'voice_job_id') || '.wav' END
    ], NULL)
    FROM character_studies s
    JOIN render_jobs j ON j.id = s.render_job_id
    WHERE s.id = study_id
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION character_study_keys(bigint);
ALTER TABLE brand_music_tracks DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
ALTER TABLE character_studies DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
