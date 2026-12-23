-- name: InsertDefaultMandate :exec
-- Version 1 of a new Brand: Approval and human QC required, ANY, Segregation of Duties off, Auto Publication off,
-- 2-4 stills, 2 talking Takes, 2 action-correction rounds.
INSERT INTO brand_mandate_versions (brand_id, version, approval_and_qc_required, approval_policy, segregation_of_duties,
                                    auto_publication, stills_min, stills_max, talking_takes_limit, action_correction_rounds_limit)
VALUES ($1, 1, true, 'any', false, false, 2, 4, 2, 2);

-- name: LockBrandForMandate :one
-- Serializes mandate changes of one Brand. NO KEY UPDATE does not block inserts that reference the Brand.
SELECT id FROM brands WHERE id = $1 FOR NO KEY UPDATE;

-- name: GetMandateInForce :one
SELECT v.id, v.version, v.created_at, u.email AS created_by,
       v.approval_and_qc_required, v.approval_policy, v.segregation_of_duties, v.auto_publication,
       v.stills_min, v.stills_max, v.talking_takes_limit, v.action_correction_rounds_limit
FROM brand_mandate_versions v
LEFT JOIN users u ON u.id = v.created_by
WHERE v.brand_id = $1
ORDER BY v.version DESC
LIMIT 1;

-- name: ListMandateVersions :many
-- Newest first.
SELECT v.id, v.version, v.created_at, u.email AS created_by,
       v.approval_and_qc_required, v.approval_policy, v.segregation_of_duties, v.auto_publication,
       v.stills_min, v.stills_max, v.talking_takes_limit, v.action_correction_rounds_limit
FROM brand_mandate_versions v
LEFT JOIN users u ON u.id = v.created_by
WHERE v.brand_id = $1
ORDER BY v.version DESC;

-- name: InsertMandateVersion :one
INSERT INTO brand_mandate_versions (brand_id, version, approval_and_qc_required, approval_policy, segregation_of_duties,
                                    auto_publication, stills_min, stills_max, talking_takes_limit, action_correction_rounds_limit, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id;

-- name: InsertMandateAuthorized :exec
INSERT INTO brand_mandate_authorized (mandate_id, user_id, role) VALUES ($1, $2, $3);

-- name: ListMandateAuthorized :many
-- Everyone every version of the Brand authorizes.
SELECT a.mandate_id, a.role, a.user_id, u.email
FROM brand_mandate_authorized a
JOIN brand_mandate_versions v ON v.id = a.mandate_id
JOIN users u ON u.id = a.user_id
WHERE v.brand_id = $1
ORDER BY u.email, a.user_id;

-- name: ListMandateCandidates :many
-- Active people who hold a role a mandate can authorize on the Brand.
SELECT u.id, u.email, a.role
FROM brand_assignments a
JOIN users u ON u.id = a.user_id
WHERE a.brand_id = $1 AND a.role IN ('brand_approver', 'publisher') AND u.disabled_at IS NULL
ORDER BY u.email, u.id;

-- name: ListAccountManagerEmails :many
-- Whom to ask about the mandate: the active Account Managers of the Brand.
SELECT u.email
FROM brand_assignments a
JOIN users u ON u.id = a.user_id
WHERE a.brand_id = $1 AND a.role = 'account_manager' AND u.disabled_at IS NULL
ORDER BY u.email;
