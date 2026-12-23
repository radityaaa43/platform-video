-- +goose Up
-- A person moves or cancels a schedule until its post starts to be sent (#262). A cancelled Publication Intent is not live: its
-- package version can be scheduled again. reschedules counts the moves; each publish job carries the count it was queued under,
-- so the job of an old time finds another count and does nothing.
-- Data impact: additive (one status, one NOT NULL column with a constant default); jobs queued before carry no count, which reads
-- as 0. Recovery is the Down section, which fails while a cancelled intent exists.

ALTER TABLE publication_intents DROP CONSTRAINT publication_intents_status_check;
ALTER TABLE publication_intents ADD CONSTRAINT publication_intents_status_check
    CHECK (status IN ('scheduled', 'held', 'upload_ready', 'sent', 'published', 'failed', 'uncertain', 'cancelled'));
ALTER TABLE publication_intents ADD COLUMN reschedules integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE publication_intents DROP COLUMN reschedules;
ALTER TABLE publication_intents DROP CONSTRAINT publication_intents_status_check;
ALTER TABLE publication_intents ADD CONSTRAINT publication_intents_status_check
    CHECK (status IN ('scheduled', 'held', 'upload_ready', 'sent', 'published', 'failed', 'uncertain'));
