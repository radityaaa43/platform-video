-- +goose Up
-- Spec #180, ticket #181: a Character Version gains the subject, pronouns and physical description that fill the Prompt
-- Templates. They are editable on a draft and freeze with the lock; the lock needs subject and pronouns (an empty
-- string means not set yet). Existing locked versions get neutral defaults so current Campaigns keep working.
-- Data impact: additive (columns with a constant default, no table rewrite) plus a backfill of the locked rows, which are
-- few. Recovery is the Down section, which drops the columns and their values.

ALTER TABLE character_versions
    ADD COLUMN subject              text NOT NULL DEFAULT '' CHECK (char_length(subject) <= 100),
    ADD COLUMN pronouns             text NOT NULL DEFAULT '' CHECK (pronouns IN ('', 'she_her', 'he_him', 'they_them')),
    ADD COLUMN physical_description text NOT NULL DEFAULT '' CHECK (char_length(physical_description) <= 4000);
UPDATE character_versions SET subject = 'person', pronouns = 'they_them' WHERE locked_at IS NOT NULL;

-- +goose Down
ALTER TABLE character_versions DROP COLUMN physical_description, DROP COLUMN pronouns, DROP COLUMN subject;
