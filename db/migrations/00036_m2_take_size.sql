-- +goose Up
-- A Take's size is kept with it so the player can seek (HTTP Range) without reading the file first. 0 is a Take made
-- before this column: the API measures the file once per request for those.
ALTER TABLE takes ADD COLUMN size_bytes bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0);

-- +goose Down
ALTER TABLE takes DROP COLUMN size_bytes;
