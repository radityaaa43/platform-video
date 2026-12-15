-- +goose Up
-- M3: a Brand's Instagram account is connected through its official login (OAuth). A connected account is mode 'api' and has
-- exactly one row in brand_account_connections holding the access token, encrypted with AES-256-GCM under a key from the
-- environment (the application encrypts; PostgreSQL never sees the key or the plaintext). The token lives in its own table
-- so that no query over brand_accounts can return it. Revoking deletes the row and returns the account to mode 'manual';
-- the application keeps mode and row in step inside one transaction.
--
-- instagram_connection_states is the OAuth `state` of a connection in progress: single use, short lived, bound to the person
-- who started it and the Brand. Only its SHA-256 is stored, so a copy of the table cannot finish anyone's connection.
-- Data impact: additive only (two new tables); recovery is the Down section.

CREATE TABLE brand_account_connections (
    account_id       bigint PRIMARY KEY,
    brand_id         bigint NOT NULL,
    token_ciphertext bytea NOT NULL CHECK (octet_length(token_ciphertext) > 28), -- 12-byte nonce + 16-byte tag + the token
    token_expires_at timestamptz NOT NULL,
    connected_by     bigint NOT NULL REFERENCES users (id),
    connected_at     timestamptz NOT NULL DEFAULT now(),
    renewed_at       timestamptz,
    FOREIGN KEY (account_id, brand_id) REFERENCES brand_accounts (id, brand_id)
);
CREATE INDEX brand_account_connections_brand_id_idx ON brand_account_connections (brand_id);
CREATE INDEX brand_account_connections_connected_by_idx ON brand_account_connections (connected_by);

CREATE TABLE instagram_connection_states (
    state_hash bytea PRIMARY KEY CHECK (octet_length(state_hash) = 32),
    brand_id   bigint NOT NULL REFERENCES brands (id),
    user_id    bigint NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL
);
CREATE INDEX instagram_connection_states_brand_id_idx ON instagram_connection_states (brand_id);
CREATE INDEX instagram_connection_states_user_id_idx ON instagram_connection_states (user_id);
CREATE INDEX instagram_connection_states_expires_at_idx ON instagram_connection_states (expires_at);

-- +goose Down
UPDATE brand_accounts SET mode = 'manual' WHERE mode = 'api';
DROP TABLE instagram_connection_states, brand_account_connections;
