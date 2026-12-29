-- name: GetVideoVersionPurge :one
-- A Video Version and where its Purge stands, for the preview.
SELECT id, version, purge_state FROM video_versions WHERE id = @id AND brand_id = @brand_id;

-- name: LockVideoVersionPurge :one
-- The same, locked: two Purges of one Video Version run one after the other.
SELECT id, version, purge_state FROM video_versions WHERE id = @id AND brand_id = @brand_id FOR UPDATE;

-- name: ListUnsentIntentsOfVideoVersions :many
-- The Publication Intents of the Video Versions' packages that have not gone to the channel: scheduled, or an upload-ready package.
SELECT i.id
FROM publication_intents i
JOIN publication_packages p ON p.id = i.package_id AND p.brand_id = i.brand_id
WHERE i.brand_id = @brand_id AND p.video_version_id = ANY(@video_version_ids::bigint[]) AND i.status IN ('scheduled', 'upload_ready')
ORDER BY i.id
FOR UPDATE OF i;

-- name: GetVideoVersionFirstLive :one
-- When the first Post of the Video Version went live: the earliest published_at of its published intents (a manual upload proof sets it to the
-- time the person posted). NULL while no Post is live. The Purge Deadline is computed from it, never stored.
SELECT min(i.published_at)::timestamptz AS first_live_at
FROM publication_intents i
JOIN publication_packages p ON p.id = i.package_id AND p.brand_id = i.brand_id
WHERE p.video_version_id = @video_version_id AND p.brand_id = @brand_id AND i.status = 'published';

-- name: ListVideoVersionsPastDay5 :many
-- The Video Versions that are not Purged and whose first Post went live at or before the cutoff, with where they belong.
SELECT v.id, v.brand_id, v.version, b.name AS brand_name, c.name AS client_name, min(i.published_at)::timestamptz AS first_live_at
FROM video_versions v
JOIN brands b ON b.id = v.brand_id
JOIN clients c ON c.id = b.client_id
JOIN publication_packages p ON p.video_version_id = v.id AND p.brand_id = v.brand_id
JOIN publication_intents i ON i.package_id = p.id AND i.brand_id = p.brand_id AND i.status = 'published'
WHERE v.purge_state <> 'purged'
GROUP BY v.id, v.brand_id, v.version, b.name, c.name
HAVING min(i.published_at) <= @cutoff::timestamptz
ORDER BY v.id;

-- name: ListRetentionEndedBrands :many
-- The Brands whose Client Retention Policy has passed (both values set, today after the contract end plus the retention months) and that
-- still hold media that is not Purged. due_date is the last day of retention.
SELECT b.id AS brand_id, b.name AS brand_name, c.id AS client_id, c.name AS client_name,
       (c.contract_end_date + c.retention_months * interval '1 month')::date AS due_date
FROM brands b
JOIN clients c ON c.id = b.client_id
WHERE (c.contract_end_date + c.retention_months * interval '1 month')::date < @today::date
  AND (EXISTS (SELECT 1 FROM video_versions WHERE brand_id = b.id AND purge_state <> 'purged')
    OR EXISTS (SELECT 1 FROM takes WHERE brand_id = b.id AND purge_state <> 'purged')
    OR EXISTS (SELECT 1 FROM reference_files WHERE brand_id = b.id AND purge_state <> 'purged')
    OR EXISTS (SELECT 1 FROM scene_versions WHERE brand_id = b.id AND purge_state <> 'purged')
    OR EXISTS (SELECT 1 FROM voice_versions WHERE brand_id = b.id AND purge_state <> 'purged')
    OR EXISTS (SELECT 1 FROM character_images WHERE brand_id = b.id AND purge_state <> 'purged')
    OR EXISTS (SELECT 1 FROM character_checks WHERE brand_id = b.id AND purge_state <> 'purged' AND object_key IS NOT NULL)
    OR EXISTS (SELECT 1 FROM character_studies s WHERE s.brand_id = b.id AND s.purge_state <> 'purged' AND cardinality(character_study_keys(s.id)) > 0)
    OR EXISTS (SELECT 1 FROM brand_music_tracks WHERE brand_id = b.id AND purge_state <> 'purged'))
ORDER BY due_date, b.id;

-- name: NotifyAgencyAdminsOfPurgeDeadline :execrows
-- One notification per Agency Admin, Video Version and stage; the unique index makes a second run tell nobody twice.
INSERT INTO notifications (user_id, brand_id, kind, video_version_id, stage)
SELECT u.id, @brand_id::bigint, 'purge_deadline', @video_version_id::bigint, @stage::text
FROM users u WHERE u.agency_role = 'agency_admin' AND u.disabled_at IS NULL
ON CONFLICT (user_id, video_version_id, stage) WHERE kind = 'purge_deadline' DO NOTHING;

-- name: ListLivePostsOfVideoVersion :many
-- The Posts (published Publication Intents) of the Video Version's packages, oldest first, with the account each is on and the Takedown Task
-- it has, if any (open or done: the Post stays published, the task says whether a person took it down).
SELECT i.id AS intent_id, a.channel, a.handle, i.published_at, t.id AS takedown_task_id, t.status AS takedown_status
FROM publication_intents i
JOIN publication_packages p ON p.id = i.package_id AND p.brand_id = i.brand_id
JOIN brand_accounts a ON a.id = i.account_id AND a.brand_id = i.brand_id
LEFT JOIN takedown_tasks t ON t.intent_id = i.id
WHERE i.brand_id = @brand_id AND p.video_version_id = @video_version_id AND i.status = 'published'
ORDER BY i.published_at, i.id;
