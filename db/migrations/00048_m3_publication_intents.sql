-- +goose Up
-- M3: scheduling and publishing a Publication Package. A Publication Intent is one version of a package scheduled for its
-- account at a local time that is stored with its IANA zone and as the UTC instant the publish worker acts on. Its status
-- is scheduled, held, sent, published, failed or uncertain (ENGINEERING.md, lifecycle rules). One version has at most one
-- live intent (scheduled, sent, published or uncertain): an uncertain one is reconciled with the channel, never replaced, so
-- a post is never made twice; a held or failed one leaves room for a new intent.
--
-- Every send is a publication_attempts row written before the channel is called, with the operation ID the intent keeps for
-- life, so a crash between the call and its answer is found afterwards (outcome NULL) and reconciled, never repeated blindly.
-- A Publication Hold records why the worker refused to send; a Takedown Task asks a person to remove material that is live
-- and lost its rights or claims. The platform never deletes a post.
-- Data impact: additive only (new tables); recovery is the Down section.

CREATE TABLE publication_intents (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id           bigint NOT NULL,
    package_id         bigint NOT NULL,
    package_version_id bigint NOT NULL,
    account_id         bigint NOT NULL,
    local_time         timestamp NOT NULL, -- the wall-clock time the Publisher chose, in time_zone
    time_zone          text NOT NULL CHECK (btrim(time_zone) <> '' AND char_length(time_zone) <= 64),
    scheduled_at       timestamptz NOT NULL, -- the same moment in UTC
    status             text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'held', 'sent', 'published', 'failed', 'uncertain')),
    external_ref       text, -- the channel's reference for the accepted send
    external_post_id   text, -- stored before the intent counts as published
    created_by         bigint NOT NULL REFERENCES users (id),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    published_at       timestamptz,
    FOREIGN KEY (package_id, brand_id) REFERENCES publication_packages (id, brand_id),
    FOREIGN KEY (package_version_id, brand_id) REFERENCES publication_package_versions (id, brand_id),
    FOREIGN KEY (account_id, brand_id) REFERENCES brand_accounts (id, brand_id),
    UNIQUE (id, brand_id),
    CHECK ((status = 'published') = (external_post_id IS NOT NULL)),
    CHECK ((status = 'published') = (published_at IS NOT NULL))
);
CREATE UNIQUE INDEX publication_intents_one_live_idx ON publication_intents (package_version_id) WHERE status IN ('scheduled', 'sent', 'published', 'uncertain');
CREATE INDEX publication_intents_brand_id_idx ON publication_intents (brand_id);
CREATE INDEX publication_intents_package_idx ON publication_intents (package_id, brand_id);
CREATE INDEX publication_intents_account_idx ON publication_intents (account_id, brand_id);
CREATE INDEX publication_intents_created_by_idx ON publication_intents (created_by);
CREATE INDEX publication_intents_status_scheduled_idx ON publication_intents (status, scheduled_at);

CREATE TABLE publication_attempts (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id     bigint NOT NULL,
    intent_id    bigint NOT NULL,
    attempt      integer NOT NULL CHECK (attempt > 0),
    operation_id text NOT NULL,
    -- NULL while the channel has not answered; 'unknown' when it may have accepted the send and the answer was lost.
    outcome      text CHECK (outcome IN ('accepted', 'refused', 'unknown')),
    external_ref text,
    started_at   timestamptz NOT NULL DEFAULT now(),
    finished_at  timestamptz,
    FOREIGN KEY (intent_id, brand_id) REFERENCES publication_intents (id, brand_id),
    UNIQUE (intent_id, attempt),
    CHECK ((outcome IS NULL) = (finished_at IS NULL))
);
CREATE INDEX publication_attempts_brand_id_idx ON publication_attempts (brand_id);

CREATE TABLE publication_holds (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id   bigint NOT NULL,
    intent_id  bigint NOT NULL,
    reason     text NOT NULL CHECK (reason IN ('usage_grant_expired', 'claim_revoked', 'approval_withdrawn', 'qc_failed', 'account_unavailable')),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (intent_id, brand_id) REFERENCES publication_intents (id, brand_id),
    UNIQUE (intent_id, reason)
);
CREATE INDEX publication_holds_brand_id_idx ON publication_holds (brand_id);

CREATE TABLE takedown_tasks (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id         bigint NOT NULL,
    intent_id        bigint NOT NULL,
    reasons          text[] NOT NULL CHECK (cardinality(reasons) > 0),
    external_post_id text NOT NULL,
    status           text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    completed_by     bigint REFERENCES users (id),
    completed_at     timestamptz,
    FOREIGN KEY (intent_id, brand_id) REFERENCES publication_intents (id, brand_id),
    CHECK ((status = 'done') = (completed_at IS NOT NULL)),
    CHECK ((status = 'done') = (completed_by IS NOT NULL))
);
-- One task per intent for good: once a person took the post down, the sweep does not ask again.
CREATE UNIQUE INDEX takedown_tasks_intent_key ON takedown_tasks (intent_id);
CREATE INDEX takedown_tasks_brand_id_idx ON takedown_tasks (brand_id);
CREATE INDEX takedown_tasks_completed_by_idx ON takedown_tasks (completed_by);

-- +goose Down
DROP TABLE takedown_tasks, publication_holds, publication_attempts, publication_intents;
