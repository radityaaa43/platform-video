-- name: ListClientSummaries :many
-- brand_count covers only the Brands the user may see: every Brand for @all_brands, else assigned ones.
SELECT c.id, c.name, count(b.id) AS brand_count
FROM clients c
LEFT JOIN brands b ON b.client_id = c.id
    AND (@all_brands::boolean OR EXISTS (
        SELECT 1 FROM brand_assignments a WHERE a.brand_id = b.id AND a.user_id = @user_id::bigint))
GROUP BY c.id
ORDER BY c.name, c.id;

-- name: GetClient :one
SELECT id, name, contract_end_date, retention_months FROM clients WHERE id = $1;

-- name: LockClient :one
SELECT id, name, contract_end_date, retention_months FROM clients WHERE id = $1 FOR UPDATE;

-- name: SetClientRetentionPolicy :exec
UPDATE clients SET contract_end_date = $2, retention_months = $3 WHERE id = $1;

-- name: ListVisibleBrands :many
-- campaign_count: the Brand's Campaigns. approval_count: submitted packages whose newest version still waits for its Approval
-- (the mandate requires one, none completes it, no Revision Request on it).
SELECT b.id, b.client_id, b.name,
       (SELECT count(*) FROM campaigns c WHERE c.brand_id = b.id)::int AS campaign_count,
       (SELECT count(*)
        FROM publication_package_versions pv
        JOIN brand_mandate_versions m ON m.id = pv.mandate_id AND m.brand_id = pv.brand_id
        WHERE pv.brand_id = b.id AND pv.status = 'submitted' AND m.approval_and_qc_required
          AND pv.version = (SELECT max(x.version) FROM publication_package_versions x WHERE x.package_id = pv.package_id AND x.brand_id = pv.brand_id)
          AND NOT EXISTS (SELECT 1 FROM package_approvals d WHERE d.package_version_id = pv.id AND d.decision = 'revision_requested')
          AND NOT EXISTS (SELECT 1 FROM package_approvals d WHERE d.package_version_id = pv.id AND d.completes)
       )::int AS approval_count
FROM brands b
WHERE b.client_id = @client_id::bigint
  AND (@all_brands::boolean OR EXISTS (
        SELECT 1 FROM brand_assignments a WHERE a.brand_id = b.id AND a.user_id = @user_id::bigint))
ORDER BY b.name, b.id;

-- name: CreateClient :one
INSERT INTO clients (name) VALUES ($1)
ON CONFLICT (lower(btrim(name))) DO NOTHING
RETURNING id, name;

-- name: RenameClient :one
UPDATE clients SET name = $2 WHERE id = $1
RETURNING id, name;

-- name: CreateBrand :one
INSERT INTO brands (client_id, name) VALUES ($1, $2)
ON CONFLICT (client_id, lower(btrim(name))) DO NOTHING
RETURNING id, client_id, name;

-- name: CreateBrandAssignment :exec
INSERT INTO brand_assignments (user_id, brand_id, role) VALUES ($1, $2, $3);
