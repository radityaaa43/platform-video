-- name: CreateInvitation :one
INSERT INTO invitations (email, agency_role, token_hash, invited_by, expires_at)
VALUES ($1, $2, $3, $4, $5)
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
INSERT INTO audit_events (actor_user_id, action, subject_type, subject_id, metadata)
VALUES ($1, $2, $3, $4, $5);

-- name: ListClients :many
SELECT id, name FROM clients ORDER BY name, id;

-- name: AgencyAdminExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE agency_role = 'agency_admin');
