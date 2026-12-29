-- +goose Up
-- Spec #180, ticket #310: a send whose music licence no longer covers it is held with its own reason.
-- Data impact: a wider CHECK; every existing row still passes. Recovery is the Down section.

ALTER TABLE publication_holds DROP CONSTRAINT publication_holds_reason_check;
ALTER TABLE publication_holds ADD CONSTRAINT publication_holds_reason_check
    CHECK (reason IN ('usage_grant_expired', 'claim_revoked', 'approval_withdrawn', 'qc_failed', 'account_unavailable', 'media_purged', 'music_license_expired'));

-- +goose Down
-- Fails while a 'music_license_expired' hold exists: an older build has no words for it.
ALTER TABLE publication_holds DROP CONSTRAINT publication_holds_reason_check;
ALTER TABLE publication_holds ADD CONSTRAINT publication_holds_reason_check
    CHECK (reason IN ('usage_grant_expired', 'claim_revoked', 'approval_withdrawn', 'qc_failed', 'account_unavailable', 'media_purged'));
