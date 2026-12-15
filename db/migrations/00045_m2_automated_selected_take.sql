-- +goose Up
-- M2 step 4: Automated QC (ADR 0011) selects the first PASS Take of a Shot itself, so nobody is recorded as having chosen
-- it: selected_by is NULL then. The PASS review the Take carries says kind 'automated' and the mandate version.
-- Data impact: relaxes one constraint, existing rows are unchanged. Recovery is the Down section, which refuses while an
-- automated selection exists.
ALTER TABLE selected_takes ALTER COLUMN selected_by DROP NOT NULL;

-- +goose Down
ALTER TABLE selected_takes ALTER COLUMN selected_by SET NOT NULL;
