-- +goose Up
-- M4: Purge (ADR-0007, amended 19 December 2026). A Purge of a Video Version deletes its own media file; Takes and Brand-owned asset
-- versions carry the same state for the Brand Purge. A Purge never deletes a row: every ID, object key, checksum, Cost Entry, Approval and Post stays. Each media row
-- carries a Purge state. 'purge_pending' is set in the transaction that starts a Purge and 'purged' in the one that follows the deletion
-- of the objects, so a Purge that stopped half-way is found and finished by running it again. Purged-at and Purged-by are set exactly when
-- the state is 'purged'. A hold with the reason 'media_purged' stops a publication intent whose file is gone.
-- Data impact: additive (columns with a constant default, no table rewrite; the CHECKs scan small tables); recovery is the Down section.

ALTER TABLE video_versions
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT video_versions_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX video_versions_purged_by_idx ON video_versions (purged_by);

ALTER TABLE takes
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT takes_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX takes_purged_by_idx ON takes (purged_by);

ALTER TABLE reference_files
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT reference_files_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX reference_files_purged_by_idx ON reference_files (purged_by);

ALTER TABLE scene_versions
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT scene_versions_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX scene_versions_purged_by_idx ON scene_versions (purged_by);

ALTER TABLE voice_versions
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT voice_versions_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX voice_versions_purged_by_idx ON voice_versions (purged_by);

ALTER TABLE character_images
    ADD COLUMN purge_state text NOT NULL DEFAULT 'available' CHECK (purge_state IN ('available', 'purge_pending', 'purged')),
    ADD COLUMN purged_at   timestamptz,
    ADD COLUMN purged_by   bigint REFERENCES users (id),
    ADD CONSTRAINT character_images_purged_check CHECK ((purge_state = 'purged') = (purged_at IS NOT NULL) AND (purge_state = 'purged') = (purged_by IS NOT NULL));
CREATE INDEX character_images_purged_by_idx ON character_images (purged_by);

ALTER TABLE publication_holds DROP CONSTRAINT publication_holds_reason_check;
ALTER TABLE publication_holds ADD CONSTRAINT publication_holds_reason_check
    CHECK (reason IN ('usage_grant_expired', 'claim_revoked', 'approval_withdrawn', 'qc_failed', 'account_unavailable', 'media_purged'));

-- +goose Down
-- Fails while a 'media_purged' hold exists: the files are gone, so those intents cannot be released.
ALTER TABLE publication_holds DROP CONSTRAINT publication_holds_reason_check;
ALTER TABLE publication_holds ADD CONSTRAINT publication_holds_reason_check
    CHECK (reason IN ('usage_grant_expired', 'claim_revoked', 'approval_withdrawn', 'qc_failed', 'account_unavailable'));
ALTER TABLE character_images DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
ALTER TABLE voice_versions DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
ALTER TABLE scene_versions DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
ALTER TABLE reference_files DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
ALTER TABLE takes DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
ALTER TABLE video_versions DROP COLUMN purged_by, DROP COLUMN purged_at, DROP COLUMN purge_state;
