-- A Character belongs to one Brand, or to the Agency when brand_id is NULL. Every query names its owner: the
-- sqlc.narg brand_id is NULL for the Agency, so no query reads across owners.

-- name: CreateCharacter :one
INSERT INTO characters (brand_id, name, persona, created_by) VALUES (sqlc.narg('brand_id')::bigint, @name, @persona, @created_by)
ON CONFLICT (coalesce(brand_id, 0), lower(btrim(name))) DO NOTHING
RETURNING id, created_at;

-- name: CreateCharacterDraft :one
-- A Character has one Character Version for now: its draft, version 1.
INSERT INTO character_versions (brand_id, character_id, version, created_by)
VALUES (sqlc.narg('brand_id')::bigint, @character_id, 1, @created_by)
RETURNING id;

-- name: ListOwnerCharacters :many
-- shortcut: one call returns every Character of the owner with its version, images and checks (below); page it
-- when a Brand holds more than a few dozen Characters.
SELECT c.id, c.name, c.persona, c.created_at, u.email AS created_by
FROM characters c
JOIN users u ON u.id = c.created_by
WHERE c.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND c.brand_id IS NULL)
ORDER BY lower(c.name), c.id;

-- name: ListOwnerCharacterVersions :many
SELECT v.id, v.character_id, v.version, v.created_at, v.locked_at, cu.email AS created_by, lu.email AS locked_by,
       v.subject, v.pronouns, v.physical_description
FROM character_versions v
JOIN users cu ON cu.id = v.created_by
LEFT JOIN users lu ON lu.id = v.locked_by
WHERE v.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND v.brand_id IS NULL)
ORDER BY v.character_id, v.version DESC;

-- name: ListOwnerCharacterImages :many
SELECT i.id, i.character_version_id, i.kind, i.original_filename, i.content_type, i.size_bytes, i.sha256, i.width, i.height,
       u.email AS created_by, i.created_at, i.purge_state, i.shows_real_person, i.license_note
FROM character_images i
JOIN users u ON u.id = i.created_by
WHERE i.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND i.brand_id IS NULL)
ORDER BY i.character_version_id, i.kind, i.id;

-- name: ListOwnerCharacterChecks :many
SELECT k.id, k.character_version_id, k.check_key, k.scene_id, s.name AS scene_name, k.setting, k.voice_version_id, vv.version AS voice_version,
       vo.name AS voice_name, k.original_filename, k.content_type, k.size_bytes, u.email AS recorded_by, k.recorded_at, k.purge_state
FROM character_checks k
JOIN users u ON u.id = k.recorded_by
LEFT JOIN scenes s ON s.id = k.scene_id
LEFT JOIN voice_versions vv ON vv.id = k.voice_version_id
LEFT JOIN voices vo ON vo.id = vv.voice_id
WHERE k.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND k.brand_id IS NULL)
ORDER BY k.character_version_id, k.id;

-- name: LockCharacterVersion :one
-- Serializes everything that changes one Character Version, so a lock and an upload never interleave.
SELECT v.id, v.locked_at
FROM character_versions v
WHERE v.character_id = @character_id AND v.version = @version
  AND (v.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND v.brand_id IS NULL))
FOR UPDATE;

-- name: InsertCharacterImage :one
-- The master portrait is replaced while the version is a draft; angle references accumulate.
INSERT INTO character_images (brand_id, character_version_id, kind, object_key, original_filename, content_type, size_bytes, sha256, width, height, created_by, shows_real_person, license_note)
VALUES (sqlc.narg('brand_id')::bigint, @character_version_id, @kind, @object_key, @original_filename, @content_type, @size_bytes, @sha256, @width, @height, @created_by, sqlc.narg('shows_real_person')::boolean, sqlc.narg('license_note')::text)
ON CONFLICT (character_version_id) WHERE kind = 'master' DO UPDATE SET
    object_key = EXCLUDED.object_key, original_filename = EXCLUDED.original_filename, content_type = EXCLUDED.content_type,
    size_bytes = EXCLUDED.size_bytes, sha256 = EXCLUDED.sha256, width = EXCLUDED.width, height = EXCLUDED.height,
    created_by = EXCLUDED.created_by, shows_real_person = EXCLUDED.shows_real_person, license_note = EXCLUDED.license_note, created_at = now()
RETURNING id;

-- name: UpsertCharacterCheck :one
-- Records the gate check check_key (not the Scene test), replacing an earlier record of it on the same draft.
INSERT INTO character_checks (brand_id, character_version_id, check_key, voice_version_id, object_key, original_filename, content_type, size_bytes, sha256, recorded_by)
VALUES (sqlc.narg('brand_id')::bigint, @character_version_id, @check_key, sqlc.narg('voice_version_id')::bigint, sqlc.narg('object_key')::text,
        sqlc.narg('original_filename')::text, sqlc.narg('content_type')::text, sqlc.narg('size_bytes')::bigint, sqlc.narg('sha256')::text, @recorded_by)
ON CONFLICT (character_version_id, check_key) WHERE check_key <> 'scene_test' DO UPDATE SET
    voice_version_id = EXCLUDED.voice_version_id, object_key = EXCLUDED.object_key, original_filename = EXCLUDED.original_filename,
    content_type = EXCLUDED.content_type, size_bytes = EXCLUDED.size_bytes, sha256 = EXCLUDED.sha256,
    recorded_by = EXCLUDED.recorded_by, recorded_at = now()
RETURNING id;

-- name: UpsertCharacterSceneCheck :one
-- Records the test in one Scene, replacing an earlier record of the same Scene on the same draft.
INSERT INTO character_checks (brand_id, character_version_id, check_key, scene_id, object_key, original_filename, content_type, size_bytes, sha256, recorded_by)
VALUES (sqlc.narg('brand_id')::bigint, @character_version_id, 'scene_test', @scene_id, @object_key, @original_filename, @content_type, @size_bytes, @sha256, @recorded_by)
ON CONFLICT (character_version_id, scene_id) WHERE check_key = 'scene_test' DO UPDATE SET
    object_key = EXCLUDED.object_key, original_filename = EXCLUDED.original_filename, content_type = EXCLUDED.content_type,
    size_bytes = EXCLUDED.size_bytes, sha256 = EXCLUDED.sha256, recorded_by = EXCLUDED.recorded_by, recorded_at = now()
RETURNING id;

-- name: UpsertCharacterSettingCheck :one
-- Records the test of an Agency-owned Character in one setting, replacing an earlier record of the same setting on the
-- same draft: spellings that differ only in case or spaces are the same.
INSERT INTO character_checks (character_version_id, check_key, setting, object_key, original_filename, content_type, size_bytes, sha256, recorded_by)
VALUES (@character_version_id, 'scene_test', @setting, @object_key, @original_filename, @content_type, @size_bytes, @sha256, @recorded_by)
ON CONFLICT (character_version_id, lower(regexp_replace(setting, '\s', '', 'g'))) WHERE setting IS NOT NULL DO UPDATE SET
    setting = EXCLUDED.setting, object_key = EXCLUDED.object_key, original_filename = EXCLUDED.original_filename, content_type = EXCLUDED.content_type,
    size_bytes = EXCLUDED.size_bytes, sha256 = EXCLUDED.sha256, recorded_by = EXCLUDED.recorded_by, recorded_at = now()
RETURNING id;

-- name: CountCharacterChecks :many
-- Recorded checks per key; the Scene test counts one per distinct Scene or setting.
SELECT check_key, count(*) AS recorded FROM character_checks WHERE character_version_id = $1 GROUP BY check_key;

-- name: SetCharacterVersionIdentity :exec
-- Only a draft changes; the caller holds its row lock.
UPDATE character_versions SET subject = @subject, pronouns = @pronouns, physical_description = @physical_description
WHERE id = @id AND locked_at IS NULL;

-- name: GetCharacterVersionIdentity :one
SELECT subject, pronouns FROM character_versions WHERE id = $1;

-- name: SetCharacterVersionLocked :exec
UPDATE character_versions SET locked_by = @locked_by, locked_at = now() WHERE id = @id AND locked_at IS NULL;

-- name: GetSceneBrand :one
SELECT id, brand_id FROM scenes WHERE id = $1;

-- name: GetCharacterImage :one
SELECT i.object_key, i.content_type, i.size_bytes, i.purge_state
FROM character_images i
JOIN character_versions v ON v.id = i.character_version_id
WHERE i.id = @id AND v.character_id = @character_id AND v.version = @version
  AND (v.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND v.brand_id IS NULL));

-- name: GetCharacterEvidence :one
SELECT k.object_key, k.content_type, k.size_bytes, k.purge_state
FROM character_checks k
JOIN character_versions v ON v.id = k.character_version_id
WHERE k.id = @id AND v.character_id = @character_id AND v.version = @version AND k.object_key IS NOT NULL
  AND (v.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND v.brand_id IS NULL));
