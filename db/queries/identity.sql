-- name: CreateInvitation :one
INSERT INTO invitations (email, agency_role, token_hash, invited_by, expires_at, brand_id, role, select_in_mandate)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id;

-- name: GetInvitationByTokenHash :one
SELECT * FROM invitations WHERE token_hash = $1;

-- name: LockInvitationByTokenHash :one
SELECT * FROM invitations WHERE token_hash = $1 FOR UPDATE;

-- name: MarkInvitationAccepted :execrows
UPDATE invitations SET accepted_at = $2
WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: RevokePendingBootstrapInvitations :exec
-- A new bootstrap link replaces any earlier one, so at most one can create the first Agency Admin.
UPDATE invitations SET revoked_at = $1
WHERE invited_by IS NULL AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: CreateUser :one
INSERT INTO users (email, password_hash, agency_role)
VALUES ($1, $2, $3)
ON CONFLICT (email) DO NOTHING
RETURNING id;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, csrf_token, created_at, last_seen_at)
VALUES ($1, $2, $3, $4, $4);

-- name: DeleteSession :one
DELETE FROM sessions WHERE token_hash = $1 RETURNING user_id;

-- name: TouchSession :one
-- Live only while within both the idle and absolute lifetime; disabled users have no live session.
UPDATE sessions s SET last_seen_at = @now::timestamptz
FROM users u
WHERE s.token_hash = @token_hash
  AND u.id = s.user_id
  AND u.disabled_at IS NULL
  AND s.last_seen_at > @idle_cutoff::timestamptz
  AND s.created_at > @absolute_cutoff::timestamptz
RETURNING u.id, u.email, u.agency_role, s.csrf_token;

-- name: InsertAuditEvent :exec
INSERT INTO audit_events (actor_user_id, action, subject_type, subject_id, metadata, brand_id)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: AgencyAdminExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE agency_role = 'agency_admin');

-- name: LockSignInSubject :exec
-- Serializes concurrent sign-ins of one account or address until the transaction ends, so parallel
-- requests cannot all pass the limit check before any of them is recorded.
SELECT pg_advisory_xact_lock(@key::bigint);

-- name: PruneSignInAttempts :exec
DELETE FROM sign_in_attempts WHERE attempted_at <= @cutoff::timestamptz;

-- name: LimitingSignInAttempt :one
-- The attempt that, while still inside the window, keeps the subject at its limit (the skip+1 most
-- recent one). No row: the subject is under its limit.
SELECT attempted_at FROM sign_in_attempts
WHERE subject = @subject AND attempted_at > @since::timestamptz
ORDER BY attempted_at DESC
OFFSET @skip::int LIMIT 1;

-- name: RecordSignInAttempt :one
INSERT INTO sign_in_attempts (subject, attempted_at) VALUES ($1, $2) RETURNING id;

-- name: ForgetSignInAttempts :exec
-- A successful sign-in clears the account's failures and its own attempt against the address.
DELETE FROM sign_in_attempts WHERE subject = $1 OR id = $2;

-- name: GetBrandName :one
SELECT name FROM brands WHERE id = $1;

-- name: GetBrandAccess :one
-- The Brand with the roles @user_id holds on it. No row: the Brand does not exist.
SELECT b.id, b.client_id, b.name,
       COALESCE(array_agg(a.role ORDER BY a.role) FILTER (WHERE a.role IS NOT NULL), '{}')::text[] AS held_roles
FROM brands b
LEFT JOIN brand_assignments a ON a.brand_id = b.id AND a.user_id = @user_id::bigint
WHERE b.id = @brand_id::bigint
GROUP BY b.id;

-- name: ListBrandMembers :many
SELECT u.id, u.email, array_agg(a.role ORDER BY a.role)::text[] AS roles
FROM brand_assignments a
JOIN users u ON u.id = a.user_id
WHERE a.brand_id = $1
GROUP BY u.id
ORDER BY u.email;

-- name: ListBrandInvitations :many
SELECT id, email, role, expires_at, accepted_at, revoked_at
FROM invitations
WHERE brand_id = $1
ORDER BY id DESC;

-- name: LockBrandInvitation :one
SELECT * FROM invitations WHERE id = $1 AND brand_id = $2 FOR UPDATE;

-- name: RevokeInvitation :execrows
UPDATE invitations SET revoked_at = $2
WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: GrantBrandAssignment :execrows
-- A role the user already holds on the Brand is left as it is.
INSERT INTO brand_assignments (user_id, brand_id, role) VALUES ($1, $2, $3)
ON CONFLICT (user_id, brand_id, role) DO NOTHING;

-- name: GetAgencyRole :one
SELECT agency_role FROM users WHERE id = $1;

-- name: GrantAgencyRoleIfNone :execrows
-- An Invitation never replaces an existing Agency-level role, so it cannot demote an Agency Admin.
UPDATE users SET agency_role = $2 WHERE id = $1 AND agency_role IS NULL;

-- name: RevokeBrandAssignment :execrows
DELETE FROM brand_assignments WHERE user_id = $1 AND brand_id = $2 AND role = $3;

-- name: ListUsers :many
SELECT id, email, agency_role, (disabled_at IS NOT NULL)::boolean AS disabled FROM users ORDER BY email;

-- name: ListUserBrandRoles :many
-- Every Brand Assignment with its Brand's name, for the Pengguna list.
SELECT a.user_id, a.brand_id, b.name AS brand_name, a.role
FROM brand_assignments a
JOIN brands b ON b.id = a.brand_id
ORDER BY a.user_id, lower(b.name), a.brand_id, a.role;

-- name: LockUser :one
SELECT id, disabled_at FROM users WHERE id = $1 FOR UPDATE;

-- name: DisableUser :exec
UPDATE users SET disabled_at = $2 WHERE id = $1;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = $1;
