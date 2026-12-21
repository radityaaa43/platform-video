-- +goose Up
-- Spec #180, ticket #198 (ADR-0014): the Step 05 lip-sync test as a Character Study. A draft Character Version's Render
-- Jobs may now also be a voice job (ElevenLabs speaks the test line) and a talking job (HeyGen Avatar IV animates a
-- still with that audio), steps a Shot keeps too; the Character-only steps stay a Character Version's. The Study's media
-- is the talking job's MP4 clip, which like a voice preview has no size in pixels.
-- Data impact: replaced CHECKs only; every existing row satisfies them (each scans its table once). Recovery is the Down
-- section, which first deletes every lip-sync Study with its Render Jobs, attempts and Cost Entries.

ALTER TABLE render_jobs
    DROP CONSTRAINT render_jobs_character_step_check,
    ADD CONSTRAINT render_jobs_character_step_check CHECK (CASE WHEN character_version_id IS NULL
        THEN step NOT IN ('master_portrait', 'trait_extraction', 'voice_description', 'voice_design')
        ELSE step IN ('master_portrait', 'trait_extraction', 'voice_description', 'voice_design', 'voice', 'talking_video') END);

ALTER TABLE character_studies
    DROP CONSTRAINT character_studies_content_type_check,
    ADD CONSTRAINT character_studies_content_type_check CHECK (content_type IN ('image/png', 'image/jpeg', 'audio/wave', 'audio/mpeg', 'video/mp4'));

-- +goose Down
-- A lip-sync Study's Render Jobs are the voice and talking jobs of a Character Version.
DELETE FROM character_studies WHERE render_job_id IN
    (SELECT id FROM render_jobs WHERE character_version_id IS NOT NULL AND step IN ('voice', 'talking_video'));
DELETE FROM cost_entries WHERE render_job_id IN
    (SELECT id FROM render_jobs WHERE character_version_id IS NOT NULL AND step IN ('voice', 'talking_video'));
DELETE FROM render_job_attempts WHERE render_job_id IN
    (SELECT id FROM render_jobs WHERE character_version_id IS NOT NULL AND step IN ('voice', 'talking_video'));
DELETE FROM render_jobs WHERE character_version_id IS NOT NULL AND step IN ('voice', 'talking_video');
ALTER TABLE character_studies
    DROP CONSTRAINT character_studies_content_type_check,
    ADD CONSTRAINT character_studies_content_type_check CHECK (content_type IN ('image/png', 'image/jpeg', 'audio/wave', 'audio/mpeg'));
ALTER TABLE render_jobs
    DROP CONSTRAINT render_jobs_character_step_check,
    ADD CONSTRAINT render_jobs_character_step_check CHECK (
        (step IN ('master_portrait', 'trait_extraction', 'voice_description', 'voice_design')) = (character_version_id IS NOT NULL));
