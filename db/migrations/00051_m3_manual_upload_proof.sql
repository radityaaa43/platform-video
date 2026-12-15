-- +goose Up
-- M3: TikTok upload-ready package and manual upload proof (#34). Until the TikTok Direct Post audit passes, a due Publication
-- Intent of a manual TikTok account is not sent: it becomes upload_ready, a package a person uploads by hand. It is published
-- only by a manual upload proof (post link and the time it was posted), kept in its own table so that an API post and a manual
-- one are never the same record without the evidence. An upload_ready intent counts as live: its version cannot be scheduled twice.
-- Data impact: additive (one status, one table); the index is rebuilt on a small table. Recovery is the Down section, which
-- fails while an upload_ready intent exists: settle those first.

ALTER TABLE publication_intents DROP CONSTRAINT publication_intents_status_check;
ALTER TABLE publication_intents ADD CONSTRAINT publication_intents_status_check
    CHECK (status IN ('scheduled', 'held', 'upload_ready', 'sent', 'published', 'failed', 'uncertain'));
DROP INDEX publication_intents_one_live_idx;
CREATE UNIQUE INDEX publication_intents_one_live_idx ON publication_intents (package_version_id) WHERE status IN ('scheduled', 'upload_ready', 'sent', 'published', 'uncertain');

CREATE TABLE manual_upload_proofs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id    bigint NOT NULL,
    intent_id   bigint NOT NULL,
    post_link   text NOT NULL CHECK (btrim(post_link) <> '' AND char_length(post_link) <= 2048),
    posted_at   timestamptz NOT NULL, -- when the person posted it, as they say
    recorded_by bigint NOT NULL REFERENCES users (id),
    recorded_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (intent_id, brand_id) REFERENCES publication_intents (id, brand_id),
    UNIQUE (intent_id)
);
CREATE INDEX manual_upload_proofs_brand_id_idx ON manual_upload_proofs (brand_id);
CREATE INDEX manual_upload_proofs_recorded_by_idx ON manual_upload_proofs (recorded_by);

-- +goose Down
DROP TABLE manual_upload_proofs;
DROP INDEX publication_intents_one_live_idx;
ALTER TABLE publication_intents DROP CONSTRAINT publication_intents_status_check;
ALTER TABLE publication_intents ADD CONSTRAINT publication_intents_status_check CHECK (status IN ('scheduled', 'held', 'sent', 'published', 'failed', 'uncertain'));
CREATE UNIQUE INDEX publication_intents_one_live_idx ON publication_intents (package_version_id) WHERE status IN ('scheduled', 'sent', 'published', 'uncertain');
