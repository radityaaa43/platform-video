-- The licensed music of a Brand Kit. Every query names the Brand, so no query reads across Brands.

-- name: InsertMusicTrack :one
INSERT INTO brand_music_tracks (brand_id, object_key, original_filename, content_type, size_bytes, sha256, license_note, valid_from, valid_until, created_by)
VALUES (@brand_id, @object_key, @original_filename, @content_type, @size_bytes, @sha256, @license_note, @valid_from, @valid_until, @created_by)
RETURNING id, created_at, (SELECT email FROM users WHERE users.id = brand_music_tracks.created_by)::text AS created_by_email;

-- name: ListMusicTracks :many
-- Newest first, the order assembly picks in.
SELECT m.id, m.original_filename, m.content_type, m.size_bytes, m.sha256, m.license_note, m.valid_from, m.valid_until, u.email AS created_by, m.created_at, m.purge_state
FROM brand_music_tracks m
JOIN users u ON u.id = m.created_by
WHERE m.brand_id = @brand_id
ORDER BY m.id DESC;

-- name: GetAssemblyMusic :one
-- The newest track whose licence covers @at; none means the video has no music.
SELECT id, object_key, original_filename, sha256, license_note, valid_from, valid_until
FROM brand_music_tracks
WHERE brand_id = @brand_id AND purge_state = 'available' AND valid_from <= @at::timestamptz AND @at::timestamptz < valid_until
ORDER BY id DESC
LIMIT 1;

-- name: GetMusicTrackPeriod :one
SELECT valid_from, valid_until FROM brand_music_tracks WHERE id = @id AND brand_id = @brand_id;
