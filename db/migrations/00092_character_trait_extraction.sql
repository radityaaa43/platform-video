-- +goose Up
-- Spec #180, ticket #195 (ADR-0014): Step 02 trait extraction is a Character Study too. Its Render Job, owned by a draft
-- Character Version like a master portrait's, runs Claude vision on a licensed reference photo; the physical description
-- it writes is kept on the Study, set once, as the Study's image is.
-- Data impact: one nullable column and two replaced CHECKs, which every existing row satisfies (they scan render_jobs
-- once). Recovery is the Down section, which first deletes every trait-extraction Study with its Render Job, attempts and
-- Cost Entry.

ALTER TABLE render_jobs
    DROP CONSTRAINT render_jobs_step_check,
    ADD CONSTRAINT render_jobs_step_check CHECK (step IN ('voice', 'talking_video', 'keyframe', 'image_to_video', 'motion_transfer',
        'master_portrait', 'trait_extraction')),
    DROP CONSTRAINT render_jobs_character_step_check,
    ADD CONSTRAINT render_jobs_character_step_check CHECK ((step IN ('master_portrait', 'trait_extraction')) = (character_version_id IS NOT NULL));

-- Up to 4000 characters, the physical description it fills.
ALTER TABLE character_studies ADD COLUMN description text CHECK (char_length(description) <= 4000);

-- +goose Down
DELETE FROM character_studies WHERE render_job_id IN (SELECT id FROM render_jobs WHERE step = 'trait_extraction');
DELETE FROM cost_entries WHERE render_job_id IN (SELECT id FROM render_jobs WHERE step = 'trait_extraction');
DELETE FROM render_job_attempts WHERE render_job_id IN (SELECT id FROM render_jobs WHERE step = 'trait_extraction');
DELETE FROM render_jobs WHERE step = 'trait_extraction';
ALTER TABLE character_studies DROP COLUMN description;
ALTER TABLE render_jobs
    DROP CONSTRAINT render_jobs_character_step_check,
    ADD CONSTRAINT render_jobs_character_step_check CHECK ((step = 'master_portrait') = (character_version_id IS NOT NULL)),
    DROP CONSTRAINT render_jobs_step_check,
    ADD CONSTRAINT render_jobs_step_check CHECK (step IN ('voice', 'talking_video', 'keyframe', 'image_to_video', 'motion_transfer', 'master_portrait'));
