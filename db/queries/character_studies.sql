-- Character Studies (ADR-0014), the results generated in Studio while a draft Character Version is prepared. Every query
-- names the owner as LockCharacterVersion does, a Brand or NULL for the Agency.

-- name: GetStudyInputs :one
-- What a master-portrait Study is filled from: the draft's subject, pronouns, physical description and master portrait.
SELECT v.subject, v.pronouns, v.physical_description,
       COALESCE(i.id, 0)::bigint AS master_id, COALESCE(i.sha256, '')::text AS master_sha256, COALESCE(i.object_key, '')::text AS master_key
FROM character_versions v
LEFT JOIN character_images i ON i.character_version_id = v.id AND i.kind = 'master' AND i.purge_state = 'available'
WHERE v.id = @id;

-- name: GetStudyScene :one
-- The newest available version of one of the Brand's Scenes: what a Scene placement Study is sent as image 2.
SELECT id, sha256, object_key FROM scene_versions
WHERE scene_id = @scene_id AND brand_id = @brand_id AND purge_state = 'available'
ORDER BY version DESC
LIMIT 1;

-- name: GetLipSyncStill :one
-- A Scene still of the draft, which a lip-sync Study may animate: a Scene test whose evidence is an image.
SELECT k.id, k.sha256::text AS sha256, k.object_key::text AS object_key
FROM character_checks k
WHERE k.id = @id AND k.character_version_id = @character_version_id AND k.check_key = 'scene_test'
  AND k.content_type IN ('image/png', 'image/jpeg') AND k.purge_state = 'available';

-- name: CountCharacterStudies :one
SELECT count(*) FROM character_studies WHERE character_version_id = @character_version_id;

-- name: InsertCharacterStudy :exec
-- With the consent answer and note of the draft's master portrait, when the Render Job is sent that portrait.
INSERT INTO character_studies (brand_id, character_version_id, render_job_id, created_by, shows_real_person, license_note)
SELECT sqlc.narg('brand_id')::bigint, v.id, j.id, @created_by::bigint, i.shows_real_person, i.license_note
FROM character_versions v
JOIN render_jobs j ON j.id = @render_job_id::bigint
LEFT JOIN character_images i ON i.character_version_id = v.id AND i.kind = 'master'
    AND j.input->'references' @> jsonb_build_array(jsonb_build_object('sha256', i.sha256))
WHERE v.id = @character_version_id::bigint;

-- name: ListCharacterStudies :many
-- The Studies of a Character Version, newest first, with what their Render Job recorded: the Prompt Template, model,
-- settings and prompt, its status and cost. chosen is whether the draft holds its image now: as its master portrait or
-- an angle, or as gate evidence; or whether its voice preview is a saved Voice Version. skin_evidence is told apart,
-- so a Study cited for skin texture can still be chosen as what its source makes of it. description is what a trait
-- extraction or voice-description Study wrote. A lip-sync Study's cost adds its voice job's, and voice_status is that job's
-- status (0 and empty for any other Study).
SELECT st.id, COALESCE(j.input->>'study_source', '')::text AS source, COALESCE(st.sha256, '')::text AS sha256,
       COALESCE(st.content_type, '')::text AS content_type,
       COALESCE(st.description, '')::text AS description, j.status, COALESCE(j.failure_code, '')::text AS failure_code, j.step, j.provider,
       COALESCE(j.input->>'template_id', '')::text AS template_id, COALESCE((j.input->>'template_version')::int, 0)::int AS template_version,
       COALESCE(j.input->>'model', '')::text AS model, COALESCE(j.input->>'settings', '')::text AS settings,
       COALESCE(j.input->>'prompt', '')::text AS prompt, j.estimated_cost_micros, j.actual_cost_micros,
       COALESCE(vj.estimated_cost_micros, 0)::bigint AS voice_estimated_micros, COALESCE(vj.actual_cost_micros, 0)::bigint AS voice_actual_micros,
       COALESCE(vj.status, '')::text AS voice_status, COALESCE(vj.failure_code, '')::text AS voice_failure_code,
       (COALESCE(st.sha256 IN (SELECT ci.sha256 FROM character_images ci WHERE ci.character_version_id = v.id
                               UNION ALL SELECT cc.sha256 FROM character_checks cc WHERE cc.character_version_id = v.id AND cc.check_key <> 'skin_texture'), false)
        OR EXISTS (SELECT 1 FROM voice_versions vv WHERE vv.object_key = st.object_key AND vv.provider_voice_id IS NOT NULL
                   AND vv.brand_id IS NOT DISTINCT FROM st.brand_id))::boolean AS chosen,
       COALESCE(st.sha256 IN (SELECT cc.sha256 FROM character_checks cc WHERE cc.character_version_id = v.id AND cc.check_key = 'skin_texture'), false)::boolean AS skin_evidence,
       u.email AS created_by, st.created_at, st.purge_state
FROM character_studies st
JOIN character_versions v ON v.id = st.character_version_id
JOIN render_jobs j ON j.id = st.render_job_id
LEFT JOIN render_jobs vj ON vj.id = (j.input->>'voice_job_id')::bigint
JOIN users u ON u.id = st.created_by
WHERE v.character_id = @character_id AND v.version = @version
  AND (v.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND v.brand_id IS NULL))
ORDER BY st.id DESC;

-- name: GetCharacterStudy :one
-- One Study of the owner's Character Version, with its file or written description; they are NULL until the job
-- succeeds. scene_id is the Scene a placement Study was sent, else 0; language is a voice preview's, prompt the voice
-- description it was designed from, and voice_saved whether a Voice Version was saved from it.
SELECT st.id, st.object_key, st.content_type, st.size_bytes, st.sha256, st.width, st.height, st.description, st.generated_voice_id,
       COALESCE(j.input->>'study_source', '')::text AS source, COALESCE(j.input->>'template_id', '')::text AS template_id,
       COALESCE(sv.scene_id, 0)::bigint AS scene_id,
       COALESCE(j.input->>'language', '')::text AS language, COALESCE(j.input->>'prompt', '')::text AS prompt,
       EXISTS (SELECT 1 FROM voice_versions vv WHERE vv.object_key = st.object_key AND vv.provider_voice_id IS NOT NULL
               AND vv.brand_id IS NOT DISTINCT FROM st.brand_id)::boolean AS voice_saved, st.purge_state,
       st.shows_real_person, st.license_note
FROM character_studies st
JOIN character_versions v ON v.id = st.character_version_id
JOIN render_jobs j ON j.id = st.render_job_id
LEFT JOIN scene_versions sv ON sv.id = (j.input->>'scene_version_id')::bigint
WHERE st.id = @id AND v.character_id = @character_id AND v.version = @version
  AND (v.brand_id = sqlc.narg('brand_id')::bigint OR (sqlc.narg('brand_id')::bigint IS NULL AND v.brand_id IS NULL));

-- name: SetCharacterStudyImage :exec
-- Set once, when the Study's Render Job succeeds: an image with its size in pixels, or a voice preview with its
-- generated voice ID. A file that arrives after a Purge makes the row Available again, so the next Purge deletes it.
UPDATE character_studies
SET purge_state = 'available', purged_at = NULL, purged_by = NULL, object_key = @object_key, content_type = @content_type, size_bytes = @size_bytes, sha256 = @sha256, width = @width, height = @height,
    generated_voice_id = sqlc.narg('generated_voice_id')::text
WHERE render_job_id = @render_job_id AND object_key IS NULL;

-- name: ReopenLipSyncStudy :exec
-- The speech of a lip-sync Study's voice job was just stored: if a Purge came first, the next one must delete it.
UPDATE character_studies SET purge_state = 'available', purged_at = NULL, purged_by = NULL
WHERE purge_state <> 'available'
  AND render_job_id IN (SELECT id FROM render_jobs WHERE step = 'talking_video' AND (input->>'voice_job_id')::bigint = @voice_job_id::bigint);

-- name: SetCharacterStudyDescription :exec
-- Set once, when a trait extraction's or voice-description Study's Render Job succeeds.
UPDATE character_studies SET description = @description WHERE render_job_id = @render_job_id AND description IS NULL;
