-- +goose Up
-- M2 step 4: the AI storyboard draft. A Storyboard Version the script planner drafted is marked, so it is reviewed and
-- locked by an Editor before production. Each draft operation is one row with its estimated and actual cost, like a
-- Render Job: it is information only (ADR 0013). The row is committed as `pending` with the estimate before the
-- planner is called, gets the actual cost right after the call, and is linked to the Ad when that is saved; a failed
-- operation keeps its row without an Ad, so a paid call that left nothing behind is still on record.

ALTER TABLE storyboard_versions ADD COLUMN drafted_by_ai boolean NOT NULL DEFAULT false;

CREATE TABLE storyboard_drafts (
    id                    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id              bigint NOT NULL REFERENCES brands (id),
    campaign_id           bigint NOT NULL,
    ad_id                 bigint,
    status                text NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed')),
    provider              text NOT NULL,
    model                 text NOT NULL DEFAULT '',
    estimated_cost_micros bigint NOT NULL CHECK (estimated_cost_micros >= 0),
    actual_cost_micros    bigint CHECK (actual_cost_micros >= 0),
    cost_source           text CHECK (cost_source IN ('provider', 'estimate')),
    failure_code          text,
    created_by            bigint NOT NULL REFERENCES users (id),
    created_at            timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (campaign_id, brand_id) REFERENCES campaigns (id, brand_id),
    FOREIGN KEY (ad_id, brand_id) REFERENCES ads (id, brand_id),
    UNIQUE (ad_id),
    CHECK ((status = 'succeeded') = (ad_id IS NOT NULL)),
    CHECK ((status = 'failed') = (failure_code IS NOT NULL)),
    CHECK (status <> 'succeeded' OR (actual_cost_micros IS NOT NULL AND cost_source IS NOT NULL)),
    CHECK ((actual_cost_micros IS NULL) = (cost_source IS NULL))
);
CREATE INDEX storyboard_drafts_brand_id_idx ON storyboard_drafts (brand_id);
CREATE INDEX storyboard_drafts_campaign_idx ON storyboard_drafts (campaign_id, brand_id);

-- The Approved Claims a drafted Shot's dialogue cites, recorded when the draft is saved (a Shot later edited or
-- duplicated keeps no citation; the lock gate of ticket #20 revalidates). Data impact: additive only, existing rows
-- are untouched; recovery is the Down section. Both keys carry brand_id, so a Shot only cites its Brand's Claims.
CREATE TABLE shot_claims (
    shot_id  bigint NOT NULL,
    brand_id bigint NOT NULL,
    claim_id bigint NOT NULL,
    PRIMARY KEY (shot_id, claim_id),
    FOREIGN KEY (shot_id, brand_id) REFERENCES shots (id, brand_id),
    FOREIGN KEY (claim_id, brand_id) REFERENCES approved_claims (id, brand_id)
);
CREATE INDEX shot_claims_claim_idx ON shot_claims (claim_id, brand_id);
CREATE INDEX shot_claims_brand_id_idx ON shot_claims (brand_id);

-- +goose Down
DROP TABLE shot_claims, storyboard_drafts;
ALTER TABLE storyboard_versions DROP COLUMN drafted_by_ai;
