-- +goose Up
-- M2 step 5: the Generation Limit per Shot and step type. Attempts are the Shot's Render Jobs of that step type (failed
-- ones included), so only what the limit was raised by and whether the Shot is stopped needs a row: an Editor's
-- extension adds extra_attempts (the audit trail keeps each one) and clears awaiting_extension. step is the limit's
-- step type: 'keyframe' (stills), 'action' (image-to-video and Motion Transfer) or 'talking' (talking videos from the Shot's locked audio).
CREATE TABLE shot_limits (
    shot_id            bigint NOT NULL,
    brand_id           bigint NOT NULL,
    step               text NOT NULL CHECK (step IN ('keyframe', 'action', 'talking')),
    extra_attempts     integer NOT NULL DEFAULT 0 CHECK (extra_attempts >= 0),
    -- The Shot stopped at its limit and waits for an Editor; version_id is the Storyboard Version it was asked from.
    awaiting_extension boolean NOT NULL DEFAULT false,
    version_id         bigint,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (shot_id, step),
    FOREIGN KEY (shot_id, brand_id) REFERENCES shots (id, brand_id),
    FOREIGN KEY (version_id, brand_id) REFERENCES storyboard_versions (id, brand_id),
    CHECK (NOT awaiting_extension OR version_id IS NOT NULL)
);
CREATE INDEX shot_limits_brand_id_idx ON shot_limits (brand_id);
CREATE INDEX shot_limits_version_idx ON shot_limits (version_id);

-- In-app notifications: one row per person told. Only the limit stop exists so far.
CREATE TABLE notifications (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id),
    brand_id   bigint NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('generation_limit_reached')),
    shot_id    bigint NOT NULL,
    version_id bigint NOT NULL,
    step       text NOT NULL CHECK (step IN ('keyframe', 'action', 'talking')),
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at    timestamptz,
    FOREIGN KEY (shot_id, brand_id) REFERENCES shots (id, brand_id),
    FOREIGN KEY (version_id, brand_id) REFERENCES storyboard_versions (id, brand_id)
);
CREATE INDEX notifications_user_idx ON notifications (user_id, id DESC);
CREATE INDEX notifications_shot_idx ON notifications (shot_id);
CREATE INDEX notifications_brand_id_idx ON notifications (brand_id);
CREATE INDEX notifications_version_idx ON notifications (version_id);

-- +goose Down
DROP TABLE notifications, shot_limits;
