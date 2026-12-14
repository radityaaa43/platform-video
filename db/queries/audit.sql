-- name: ListAuditEvents :many
-- Newest first, one page after @before_id. Each filter is optional; the primary key orders the scan.
SELECT e.id, e.created_at, e.action, e.subject_type, e.subject_id, e.metadata,
       e.actor_user_id, u.email AS actor_email, e.brand_id, b.name AS brand_name
FROM audit_events e
LEFT JOIN users u ON u.id = e.actor_user_id
LEFT JOIN brands b ON b.id = e.brand_id
WHERE (sqlc.narg(brand_id)::bigint IS NULL OR e.brand_id = sqlc.narg(brand_id))
  AND (sqlc.narg(actor_id)::bigint IS NULL OR e.actor_user_id = sqlc.narg(actor_id))
  AND (sqlc.narg(action)::text IS NULL OR e.action = sqlc.narg(action))
  AND (sqlc.narg(before_id)::bigint IS NULL OR e.id < sqlc.narg(before_id))
ORDER BY e.id DESC
LIMIT @page_size;

-- name: ListAuditActions :many
SELECT DISTINCT action FROM audit_events ORDER BY action;

-- name: ListAuditBrands :many
SELECT b.id, b.name, c.name AS client_name
FROM brands b JOIN clients c ON c.id = b.client_id
ORDER BY c.name, b.name, b.id;

-- name: ListAuditPeople :many
SELECT id, email FROM users ORDER BY email;

-- name: InsertDeniedAccessEvent :exec
-- The Brand may not exist (a probe of a made-up ID), so the Brand reference is set only when it does;
-- the attempted ID is always kept as the subject. With @unassigned_only, nothing is recorded when the actor holds
-- a role on the Brand: their 404 is a missing resource inside their own Brand, not a probe of another one.
INSERT INTO audit_events (actor_user_id, action, subject_type, subject_id, metadata, brand_id)
SELECT @actor_id, @action, 'brand', @subject_id, @metadata, (SELECT id FROM brands WHERE id = @subject_id)
WHERE NOT (@unassigned_only::boolean
           AND EXISTS (SELECT 1 FROM brand_assignments WHERE user_id = @actor_id AND brand_id = @subject_id));
