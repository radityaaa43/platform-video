-- +goose Up
-- ADR-0014: whether a master portrait shows a real person, with the licence or consent note that requires. NULL means
-- no answer was recorded: angle references, and portraits uploaded before the question. A Purge keeps both.
ALTER TABLE character_images
    ADD COLUMN shows_real_person boolean,
    ADD COLUMN license_note      text,
    ADD CONSTRAINT character_images_license_note_check CHECK ((license_note IS NOT NULL) = (shows_real_person IS TRUE));

-- +goose Down
ALTER TABLE character_images DROP COLUMN license_note, DROP COLUMN shows_real_person;
