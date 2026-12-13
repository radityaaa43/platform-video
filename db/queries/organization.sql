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
SELECT id, name FROM clients WHERE id = $1;

-- name: ListVisibleBrands :many
SELECT b.id, b.client_id, b.name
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
