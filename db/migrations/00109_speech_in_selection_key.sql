-- +goose Up
-- The selection key of an assembled Video Version now names each Shot's audio Take too ("shot:take:audio"). Existing keys
-- are rewritten to what the current inputs come to, so the upgrade assembles nothing again.
UPDATE video_versions v SET selection_key = (
    SELECT string_agg(p.part || COALESCE(':' || au.id, ''), ',' ORDER BY p.ord)
    FROM unnest(string_to_array(v.selection_key, ',')) WITH ORDINALITY AS p(part, ord)
    LEFT JOIN LATERAL (
        SELECT a.id FROM takes a JOIN render_jobs j ON j.id = a.render_job_id
        WHERE a.shot_id = split_part(p.part, ':', 1)::bigint AND a.kind = 'audio' AND j.step = 'voice' AND j.status = 'succeeded'
        ORDER BY a.id LIMIT 1
    ) au ON true)
WHERE v.selection_key <> '';

UPDATE video_assembly_failures v SET selection_key = (
    SELECT string_agg(p.part || COALESCE(':' || au.id, ''), ',' ORDER BY p.ord)
    FROM unnest(string_to_array(v.selection_key, ',')) WITH ORDINALITY AS p(part, ord)
    LEFT JOIN LATERAL (
        SELECT a.id FROM takes a JOIN render_jobs j ON j.id = a.render_job_id
        WHERE a.shot_id = split_part(p.part, ':', 1)::bigint AND a.kind = 'audio' AND j.step = 'voice' AND j.status = 'succeeded'
        ORDER BY a.id LIMIT 1
    ) au ON true)
WHERE v.selection_key <> '';

-- +goose Down
UPDATE video_versions SET selection_key = regexp_replace(selection_key, '(\d+:\d+):\d+', '\1', 'g');
UPDATE video_assembly_failures SET selection_key = regexp_replace(selection_key, '(\d+:\d+):\d+', '\1', 'g');
