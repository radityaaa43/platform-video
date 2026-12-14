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

-- name: SearchCatalog :many
-- Products, SKUs and reference files whose name contains @term, only in Brands where @user_id holds one of
-- @roles. The Brand scope is part of the query, so rows and total never include another Brand's material.
-- strpos, not LIKE: the term is plain text, with no wildcards to escape.
-- shortcut: a scan of the actor's Brands with offset paging and no text index; add a trigram index or keyset paging when EXPLAIN shows need (ENGINEERING.md).
WITH my_brands AS (
    SELECT DISTINCT brand_id FROM brand_assignments WHERE user_id = @user_id::bigint AND role = ANY(@roles::text[])
), hits AS (
    SELECT 'product'::text AS kind, 0 AS rank, p.id, p.brand_id, p.id AS product_id,
           NULL::bigint AS sku_id, NULL::integer AS version, p.name, ''::text AS context
    FROM products p JOIN my_brands m ON m.brand_id = p.brand_id
    WHERE strpos(lower(p.name), lower(@term::text)) > 0
    UNION ALL
    SELECT 'sku', 1, k.id, k.brand_id, k.product_id, k.id, NULL, k.name, p.name
    FROM skus k JOIN my_brands m ON m.brand_id = k.brand_id JOIN products p ON p.id = k.product_id
    WHERE strpos(lower(k.name), lower(@term::text)) > 0
    UNION ALL
    SELECT 'reference', 2, r.id, r.brand_id, k.product_id, r.sku_id, r.version, r.original_filename, k.name
    FROM reference_files r JOIN my_brands m ON m.brand_id = r.brand_id JOIN skus k ON k.id = r.sku_id
    WHERE strpos(lower(r.original_filename), lower(@term::text)) > 0
)
SELECT h.kind, h.id, h.brand_id, b.name AS brand_name, c.name AS client_name, h.product_id, h.sku_id, h.version,
       h.name, h.context, count(*) OVER ()::bigint AS total
FROM hits h
JOIN brands b ON b.id = h.brand_id
JOIN clients c ON c.id = b.client_id
ORDER BY h.rank, lower(h.name), h.id
LIMIT @page_size::integer OFFSET @page_offset::integer;
