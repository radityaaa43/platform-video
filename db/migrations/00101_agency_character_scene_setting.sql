-- +goose Up
-- The Scene test of an Agency-owned Character (ADR-0008) names its setting in words, such as a cafe: the Agency owns no
-- Scene, and a Brand's Scene is Client material that never enters a library other Brands' staff open. A Brand's
-- Character still cites a Scene. Two spellings that differ only in case or spaces are one setting.
-- Data impact: additive (a nullable column); no Agency-owned row has a Scene, since the service always refused one.
-- Recovery is the Down section, which fails while a check names a setting.

ALTER TABLE character_checks
    ADD COLUMN setting text,
    DROP CONSTRAINT character_checks_check, -- (check_key = 'scene_test') = (scene_id IS NOT NULL)
    ADD CONSTRAINT character_checks_scene_check CHECK ((scene_id IS NOT NULL) = (check_key = 'scene_test' AND brand_id IS NOT NULL)),
    ADD CONSTRAINT character_checks_setting_check CHECK ((setting IS NOT NULL) = (check_key = 'scene_test' AND brand_id IS NULL)),
    ADD CONSTRAINT character_checks_setting_text_check CHECK (btrim(setting) <> '' AND char_length(setting) <= 100);
CREATE UNIQUE INDEX character_checks_one_per_setting ON character_checks (character_version_id, lower(regexp_replace(setting, '\s', '', 'g'))) WHERE setting IS NOT NULL;

-- +goose Down
DROP INDEX character_checks_one_per_setting;
ALTER TABLE character_checks
    DROP CONSTRAINT character_checks_setting_text_check,
    DROP CONSTRAINT character_checks_setting_check,
    DROP CONSTRAINT character_checks_scene_check,
    DROP COLUMN setting,
    ADD CONSTRAINT character_checks_check CHECK ((check_key = 'scene_test') = (scene_id IS NOT NULL));
