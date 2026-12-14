-- name: ListMyBrands :many
-- Only Brands @user_id holds an assignment on, whatever the user's Agency-level role.
SELECT b.id, b.client_id, c.name AS client_name, b.name,
       array_agg(a.role ORDER BY a.role)::text[] AS roles
FROM brand_assignments a
JOIN brands b ON b.id = a.brand_id
JOIN clients c ON c.id = b.client_id
WHERE a.user_id = $1
GROUP BY b.id, c.id
ORDER BY c.name, b.name, b.id;

-- name: ListBrandProducts :many
SELECT id, name FROM products WHERE brand_id = $1 ORDER BY lower(name), id;

-- name: ListBrandSKUs :many
SELECT id, product_id, name FROM skus WHERE brand_id = $1 ORDER BY lower(name), id;

-- name: GetProduct :one
SELECT id, name FROM products WHERE id = $1 AND brand_id = $2;

-- name: ListProductSKUs :many
SELECT id, product_id, name FROM skus WHERE product_id = $1 AND brand_id = $2 ORDER BY lower(name), id;

-- name: GetSKU :one
SELECT id, product_id, name FROM skus WHERE id = $1 AND brand_id = $2;

-- name: CreateProduct :one
INSERT INTO products (brand_id, name) VALUES ($1, $2)
ON CONFLICT (brand_id, lower(btrim(name))) DO NOTHING
RETURNING id, name;

-- name: CreateSKU :one
INSERT INTO skus (brand_id, product_id, name) VALUES ($1, $2, $3)
ON CONFLICT (product_id, lower(btrim(name))) DO NOTHING
RETURNING id, product_id, name;
