-- +goose Up
-- M2 step 4 / M3: Approval of a Publication Package by a Brand Approver. A submitted version records the mandate version in
-- force at submission, which fixes its Approval Policy (ANY or ALL). Each decision is its own row, inserted and never
-- updated: who decided, when, what, with which comment, under which mandate version.
--
-- A Revision Request blocks the version whatever the policy. `completes` marks the one approval that satisfied the policy (the
-- first for ANY, the last required one for ALL), so the outcome of a version is read, never recomputed against a mandate
-- that has moved on; the partial unique index allows at most one such row per version.
-- Data impact: additive, plus mandate_id on versions that are already submitted (filled with the version in force now, the
-- nearest record there is); recovery is the Down section.

-- A decision names its mandate version and the Brand it belongs to in one key.
ALTER TABLE brand_mandate_versions ADD CONSTRAINT brand_mandate_versions_id_brand_key UNIQUE (id, brand_id);

ALTER TABLE publication_package_versions ADD COLUMN mandate_id bigint;
UPDATE publication_package_versions v SET mandate_id = (
    SELECT m.id FROM brand_mandate_versions m WHERE m.brand_id = v.brand_id ORDER BY m.version DESC LIMIT 1
) WHERE v.status = 'submitted';
ALTER TABLE publication_package_versions
    ADD FOREIGN KEY (mandate_id, brand_id) REFERENCES brand_mandate_versions (id, brand_id),
    ADD CHECK ((status = 'submitted') = (mandate_id IS NOT NULL));
CREATE INDEX publication_package_versions_mandate_idx ON publication_package_versions (mandate_id, brand_id);

CREATE TABLE package_approvals (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brand_id           bigint NOT NULL,
    package_version_id bigint NOT NULL,
    approver_id        bigint NOT NULL REFERENCES users (id),
    mandate_id         bigint NOT NULL,
    decision           text NOT NULL CHECK (decision IN ('approved', 'revision_requested')),
    comment            text NOT NULL DEFAULT '' CHECK (char_length(comment) <= 1000),
    completes          boolean NOT NULL DEFAULT false,
    decided_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (package_version_id, brand_id) REFERENCES publication_package_versions (id, brand_id),
    FOREIGN KEY (mandate_id, brand_id) REFERENCES brand_mandate_versions (id, brand_id),
    UNIQUE (package_version_id, approver_id),
    CHECK (decision <> 'revision_requested' OR btrim(comment) <> ''),
    CHECK (NOT completes OR decision = 'approved')
);
CREATE UNIQUE INDEX package_approvals_one_completing_idx ON package_approvals (package_version_id) WHERE completes;
CREATE INDEX package_approvals_brand_id_idx ON package_approvals (brand_id);
CREATE INDEX package_approvals_approver_idx ON package_approvals (approver_id);
CREATE INDEX package_approvals_mandate_idx ON package_approvals (mandate_id, brand_id);

-- +goose Down
DROP TABLE package_approvals;
ALTER TABLE publication_package_versions DROP COLUMN mandate_id;
ALTER TABLE brand_mandate_versions DROP CONSTRAINT brand_mandate_versions_id_brand_key;
