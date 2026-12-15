-- name: DeleteExpiredConnectionStates :exec
DELETE FROM instagram_connection_states WHERE expires_at <= @now;

-- name: InsertConnectionState :exec
INSERT INTO instagram_connection_states (state_hash, brand_id, user_id, expires_at) VALUES (@state_hash, @brand_id, @user_id, @expires_at);

-- name: ConsumeConnectionState :one
-- Single use: the row is gone after the first callback, whether or not the connection then succeeds.
DELETE FROM instagram_connection_states WHERE state_hash = @state_hash AND expires_at > @now RETURNING brand_id, user_id;

-- name: UpsertInstagramAccount :one
-- The Brand's account of that handle, in any letter case, becomes mode 'api' (a manual one keeps its id, so its packages stay
-- attached); otherwise a new one is recorded. The handle takes Instagram's own spelling.
INSERT INTO brand_accounts (brand_id, channel, handle, mode, created_by) VALUES (@brand_id, 'instagram', @handle, 'api', @created_by)
ON CONFLICT (brand_id, channel, lower(handle)) DO UPDATE SET mode = 'api', handle = EXCLUDED.handle
RETURNING id, created_at;

-- name: UpsertAccountConnection :exec
INSERT INTO brand_account_connections (account_id, brand_id, token_ciphertext, token_expires_at, connected_by, connected_at)
VALUES (@account_id, @brand_id, @token_ciphertext, @token_expires_at, @connected_by, @now)
ON CONFLICT (account_id) DO UPDATE
SET token_ciphertext = EXCLUDED.token_ciphertext, token_expires_at = EXCLUDED.token_expires_at,
    connected_by = EXCLUDED.connected_by, connected_at = EXCLUDED.connected_at, renewed_at = NULL;

-- name: GetAccountForUpdate :one
-- Locks the account row, so a revoke and a renewal of one account never interleave.
SELECT id, channel, handle, mode FROM brand_accounts WHERE id = @id AND brand_id = @brand_id FOR UPDATE;

-- name: GetAccountConnection :one
SELECT token_ciphertext, token_expires_at FROM brand_account_connections WHERE account_id = @account_id AND brand_id = @brand_id;

-- name: RenewAccountConnection :execrows
-- Compare-and-set on the ciphertext that was refreshed: a reconnection that landed meanwhile is not overwritten.
UPDATE brand_account_connections SET token_ciphertext = @token_ciphertext, token_expires_at = @token_expires_at, renewed_at = @now
WHERE account_id = @account_id AND brand_id = @brand_id AND token_ciphertext = @previous_ciphertext;

-- name: DeleteAccountConnection :execrows
DELETE FROM brand_account_connections WHERE account_id = @account_id AND brand_id = @brand_id;

-- name: SetAccountManual :exec
UPDATE brand_accounts SET mode = 'manual' WHERE id = @id AND brand_id = @brand_id;

-- name: GetAccount :one
SELECT id, channel, handle, mode, created_at FROM brand_accounts WHERE id = @id AND brand_id = @brand_id;
