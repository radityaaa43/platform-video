-- +goose Up
-- M2 step 1: failed sign-in attempts, kept to throttle sign-in per account and per client address.
-- subject is a SHA-256 digest of the throttled key (email or client address), not the raw value.

CREATE TABLE sign_in_attempts (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subject      bytea NOT NULL,
    attempted_at timestamptz NOT NULL
);
-- Counting the recent attempts of one subject, and pruning old rows of all subjects.
CREATE INDEX sign_in_attempts_subject_idx ON sign_in_attempts (subject, attempted_at);
CREATE INDEX sign_in_attempts_attempted_at_idx ON sign_in_attempts (attempted_at);

-- +goose Down
DROP TABLE sign_in_attempts;
