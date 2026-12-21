-- +goose Up
-- Spec #180, ticket #197 (ADR-0014): SOP Step 04 inside Studio. A voice-description Study is a Render Job of a draft
-- Character Version that writes the ElevenLabs Voice Design prompt from the master portrait; a voice-design Study is one
-- that designs a voice preview from that description. The first keeps its description (the column trait extraction set
-- up), the second its preview audio and the ElevenLabs generated_voice_id a Voice Version is created from.
-- Data impact: an additive column and replaced CHECKs that every existing row satisfies (each scans its table once).
-- Recovery is the Down section, which first deletes every voice Study with its Render Job, attempts and Cost Entry.

ALTER TABLE render_jobs
    DROP CONSTRAINT render_jobs_step_check,
    ADD CONSTRAINT render_jobs_step_check CHECK (step IN ('voice', 'talking_video', 'keyframe', 'image_to_video', 'motion_transfer',
        'master_portrait', 'trait_extraction', 'voice_description', 'voice_design')),
    DROP CONSTRAINT render_jobs_character_step_check,
    ADD CONSTRAINT render_jobs_character_step_check CHECK (
        (step IN ('master_portrait', 'trait_extraction', 'voice_description', 'voice_design')) = (character_version_id IS NOT NULL));

ALTER TABLE character_studies
    ADD COLUMN generated_voice_id text CHECK (generated_voice_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    DROP CONSTRAINT character_studies_content_type_check,
    ADD CONSTRAINT character_studies_content_type_check CHECK (content_type IN ('image/png', 'image/jpeg', 'audio/wave', 'audio/mpeg')),
    DROP CONSTRAINT character_studies_check,
    -- A file is all of key, type, size and checksum; an image also has its size in pixels, a voice preview its generated
    -- voice ID instead.
    ADD CONSTRAINT character_studies_check CHECK ((object_key IS NULL) = (content_type IS NULL) AND (object_key IS NULL) = (size_bytes IS NULL)
        AND (object_key IS NULL) = (sha256 IS NULL)
        AND (width IS NOT NULL) = COALESCE(content_type LIKE 'image/%', false) AND (height IS NOT NULL) = COALESCE(content_type LIKE 'image/%', false)
        AND (generated_voice_id IS NOT NULL) = COALESCE(content_type LIKE 'audio/%', false));

-- +goose Down
DELETE FROM character_studies WHERE content_type LIKE 'audio/%'
    OR render_job_id IN (SELECT id FROM render_jobs WHERE step IN ('voice_description', 'voice_design'));
DELETE FROM cost_entries WHERE render_job_id IN (SELECT id FROM render_jobs WHERE step IN ('voice_description', 'voice_design'));
DELETE FROM render_job_attempts WHERE render_job_id IN (SELECT id FROM render_jobs WHERE step IN ('voice_description', 'voice_design'));
DELETE FROM render_jobs WHERE step IN ('voice_description', 'voice_design');
ALTER TABLE character_studies
    DROP CONSTRAINT character_studies_check,
    ADD CONSTRAINT character_studies_check CHECK ((object_key IS NULL) = (content_type IS NULL) AND (object_key IS NULL) = (size_bytes IS NULL)
        AND (object_key IS NULL) = (sha256 IS NULL) AND (object_key IS NULL) = (width IS NULL) AND (object_key IS NULL) = (height IS NULL)),
    DROP CONSTRAINT character_studies_content_type_check,
    ADD CONSTRAINT character_studies_content_type_check CHECK (content_type IN ('image/png', 'image/jpeg')),
    DROP COLUMN generated_voice_id;
ALTER TABLE render_jobs
    DROP CONSTRAINT render_jobs_character_step_check,
    ADD CONSTRAINT render_jobs_character_step_check CHECK ((step IN ('master_portrait', 'trait_extraction')) = (character_version_id IS NOT NULL)),
    DROP CONSTRAINT render_jobs_step_check,
    ADD CONSTRAINT render_jobs_step_check CHECK (step IN ('voice', 'talking_video', 'keyframe', 'image_to_video', 'motion_transfer',
        'master_portrait', 'trait_extraction'));
