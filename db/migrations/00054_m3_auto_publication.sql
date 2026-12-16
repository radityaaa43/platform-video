-- +goose Up
-- M3: Auto Publication (#35, ADR-0012). A Publication Intent made by the platform, not by a Publisher, is marked automatic. A
-- package version gets at most one automatic intent for life, so a trigger that fires twice, or fires again after the first
-- intent was held or failed, never schedules a second send: a person decides what happens to a held intent.
-- Data impact: additive (one NOT NULL column with a constant default, one partial unique index on a small table). Recovery is
-- the Down section.

ALTER TABLE publication_intents ADD COLUMN automatic boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX publication_intents_one_automatic_idx ON publication_intents (package_version_id) WHERE automatic;

-- +goose Down
DROP INDEX publication_intents_one_automatic_idx;
ALTER TABLE publication_intents DROP COLUMN automatic;
