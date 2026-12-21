-- +goose Up
-- #183: a Voice Version records the Provider that speaks it and that Provider's voice ID; speech sends this ID. A version
-- saved before has neither, and the Storyboard lock refuses new speech from it.
-- Data impact: additive (two nullable columns and one CHECK). The CHECK scans the small table once.
-- Recovery is the Down section, which drops the columns.
ALTER TABLE voice_versions ADD COLUMN provider text, ADD COLUMN provider_voice_id text,
    ADD CONSTRAINT voice_versions_provider_check CHECK (
        provider IS NULL AND provider_voice_id IS NULL
        OR provider = 'elevenlabs' AND provider_voice_id ~ '^[A-Za-z0-9_-]{1,64}$');

-- +goose Down
ALTER TABLE voice_versions DROP COLUMN provider_voice_id, DROP COLUMN provider;
