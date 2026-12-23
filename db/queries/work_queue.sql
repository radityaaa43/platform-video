-- name: ListDraftStoryboardVersions :many
-- The Storyboard Versions still waiting to be locked, in the Brands where @user_id holds one of @roles. The Brand scope is
-- part of the query, so no row of another Brand is ever read. Newest first.
-- shortcut: the first 50 only and no paging; page it when an Editor's draft list outgrows that.
SELECT sv.id AS version_id, sv.brand_id, b.name AS brand_name, ca.id AS campaign_id, ca.name AS campaign_name,
       a.id AS ad_id, v.id AS variant_id, v.position AS variant_position
FROM storyboard_versions sv
JOIN variants v ON v.id = sv.variant_id
JOIN ads a ON a.id = v.ad_id
JOIN campaigns ca ON ca.id = a.campaign_id
JOIN brands b ON b.id = sv.brand_id
WHERE sv.locked_at IS NULL
  AND sv.brand_id IN (SELECT ba.brand_id FROM brand_assignments ba WHERE ba.user_id = @user_id::bigint AND ba.role = ANY(@roles::text[]))
ORDER BY sv.id DESC
LIMIT 50;

-- name: ListVariantsWithShotsWithoutPassTake :many
-- Per Variant, how many Shots of its latest Storyboard Version have no video Take with QC PASS (a passed keyframe still is
-- not one), when that version is locked (a draft has no Takes yet and is on the list of drafts). Brand scope as ListDraftStoryboardVersions. Newest first.
-- shortcut: the first 50 only and no paging.
SELECT sv.brand_id, b.name AS brand_name, ca.id AS campaign_id, ca.name AS campaign_name, a.id AS ad_id, v.id AS variant_id,
       v.position AS variant_position, count(*)::int AS shots
FROM storyboard_versions sv
JOIN variants v ON v.id = sv.variant_id
JOIN ads a ON a.id = v.ad_id
JOIN campaigns ca ON ca.id = a.campaign_id
JOIN brands b ON b.id = sv.brand_id
JOIN storyboard_shots ss ON ss.storyboard_version_id = sv.id
WHERE sv.locked_at IS NOT NULL
  AND sv.version = (SELECT max(x.version) FROM storyboard_versions x WHERE x.variant_id = sv.variant_id)
  AND sv.brand_id IN (SELECT ba.brand_id FROM brand_assignments ba WHERE ba.user_id = @user_id::bigint AND ba.role = ANY(@roles::text[]))
  AND NOT EXISTS (
      SELECT 1 FROM takes t JOIN take_reviews r ON r.take_id = t.id AND r.result = 'PASS' WHERE t.shot_id = ss.shot_id AND t.kind = 'video')
GROUP BY sv.id, sv.brand_id, b.name, ca.id, ca.name, a.id, v.id, v.position
ORDER BY sv.id DESC
LIMIT 50;

-- name: ListOverduePurges :many
-- The Video Versions a person was told are past their Purge Deadline (the overdue reminder) and that are not Purged yet.
SELECT vv.id AS video_version_id, vv.version, b.id AS brand_id, b.name AS brand_name, c.id AS campaign_id, c.name AS campaign_name,
       a.id AS ad_id, var.id AS variant_id, var.position AS variant_position
FROM notifications n
JOIN video_versions vv ON vv.id = n.video_version_id
JOIN brands b ON b.id = n.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id
JOIN variants var ON var.id = sv.variant_id
JOIN ads a ON a.id = var.ad_id
JOIN campaigns c ON c.id = a.campaign_id
WHERE n.user_id = @user_id AND n.kind = 'purge_deadline' AND n.stage = 'overdue' AND vv.purge_state <> 'purged'
ORDER BY n.id;

-- name: ListHandoffs :many
-- Everything handed from one person to the next that waits for @user_id, in one query over their Brands: what each kind means is
-- said where it is picked below. mine is the one place that says what the person may do in a Brand, from the roles the access
-- policy gives for each action, so no row of a Brand without such a role is ever read.
-- packages is the newest version of each package with the Publication Intent of that version that ListPublicationPackages reads: the
-- live one, else the newest. current is false once a newer Video Version of the Variant has
-- packages, or the video is Purged: the older package is then no work to submit, revise or schedule. A Brand Approver is
-- still asked about it, as on the Persetujuan ("Approvals") page.
-- shortcut: the first 200 only, most urgent kind first, and no paging; page it when a person has more waiting than that.
WITH mine AS (
    SELECT ba.brand_id,
           bool_or(ba.role = ANY(@storyboard_roles::text[])) AS storyboards,
           bool_or(ba.role = ANY(@package_roles::text[])) AS packages,
           -- Who may publish is decided here and nowhere below, as access.AuthorizeScheduling does: a Publisher only when the mandate selects them.
           bool_or(ba.role = ANY(@publish_roles::text[]) AND (ba.role <> 'publisher' OR EXISTS (
               SELECT 1 FROM brand_mandate_authorized au
               WHERE au.user_id = @user_id::bigint AND au.role = 'publisher'
                 AND au.mandate_id = (SELECT m.id FROM brand_mandate_versions m WHERE m.brand_id = ba.brand_id ORDER BY m.version DESC LIMIT 1)
           ))) AS publishes,
           bool_or(ba.role = ANY(@decide_roles::text[])) AND EXISTS (
               SELECT 1 FROM brand_mandate_authorized au
               WHERE au.user_id = @user_id::bigint AND au.role = 'brand_approver'
                 AND au.mandate_id = (SELECT m.id FROM brand_mandate_versions m WHERE m.brand_id = ba.brand_id ORDER BY m.version DESC LIMIT 1)
           ) AS decides
    FROM brand_assignments ba
    WHERE ba.user_id = @user_id::bigint
    GROUP BY ba.brand_id
), packages AS (
    SELECT p.id, p.brand_id, sv.variant_id, pv.id AS version_id, pv.status, mine.packages AS edits, mine.publishes, mine.decides,
           vv.purge_state = 'available' AND vv.id = max(vv.id) OVER (PARTITION BY sv.variant_id) AS current,
           COALESCE(m.approval_and_qc_required, true) AS approval_required,
           EXISTS (SELECT 1 FROM package_approvals d WHERE d.package_version_id = pv.id AND d.decision = 'revision_requested') AS revised,
           EXISTS (SELECT 1 FROM package_approvals d WHERE d.package_version_id = pv.id AND d.completes) AS approved,
           (a.channel = 'instagram' AND a.mode = 'api' OR a.channel = 'tiktok' AND a.mode = 'manual') AS deliverable,
           last.id AS intent_id, last.status AS intent_status
    FROM mine
    JOIN publication_packages p ON p.brand_id = mine.brand_id
    JOIN LATERAL (
        SELECT x.id, x.status, x.mandate_id FROM publication_package_versions x WHERE x.package_id = p.id ORDER BY x.version DESC LIMIT 1
    ) pv ON true
    JOIN brand_accounts a ON a.id = p.account_id
    JOIN video_versions vv ON vv.id = p.video_version_id
    JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id
    LEFT JOIN brand_mandate_versions m ON m.id = pv.mandate_id
    LEFT JOIN LATERAL (
        SELECT i.id, i.status FROM publication_intents i WHERE i.package_id = p.id AND i.package_version_id = pv.id
        ORDER BY (i.status IN ('held', 'failed', 'cancelled')), i.id DESC LIMIT 1
    ) last ON true
    WHERE mine.packages OR mine.publishes OR mine.decides
), handoffs (urgency, kind, brand_id, campaign_id, variant_id, package_id, intent_id, amount) AS (
    -- A live or possibly live Post a person has to take down.
    SELECT 1, 'takedown_task', t.brand_id, iv.campaign_id, iv.variant_id, i.package_id, i.id, 1
    FROM mine
    JOIN takedown_tasks t ON t.brand_id = mine.brand_id AND t.status = 'open'
    JOIN publication_intents i ON i.id = t.intent_id
    JOIN intent_variants iv ON iv.intent_id = i.id
    WHERE mine.publishes
    UNION ALL
    -- A submitted package the person is authorized to decide on and has not.
    SELECT 2, 'package_to_decide', k.brand_id, NULL, k.variant_id, k.id, NULL, 1
    FROM packages k
    WHERE k.decides AND k.status = 'submitted' AND k.approval_required AND NOT k.revised AND NOT k.approved
      AND NOT EXISTS (SELECT 1 FROM package_approvals d WHERE d.package_version_id = k.version_id AND d.approver_id = @user_id::bigint)
    UNION ALL
    -- A send whose result is unknown, until a retry or the channel settles it. It comes before a Publication Hold, which is known not to
    -- be posted: this one's time has passed and it may be live or missed. For the same reason a newer Video Version does not hide it.
    -- With a Takedown Task it is listed as that task, and not again once a person has taken the post down: a retry could post it again.
    SELECT 3, 'publication_uncertain', i.brand_id, iv.campaign_id, iv.variant_id, i.package_id, i.id, 1
    FROM mine
    JOIN publication_intents i ON i.brand_id = mine.brand_id AND i.status = 'uncertain'
    JOIN intent_variants iv ON iv.intent_id = i.id
    WHERE mine.publishes AND NOT EXISTS (SELECT 1 FROM takedown_tasks t WHERE t.intent_id = i.id)
    UNION ALL
    -- A Publication Hold nobody has scheduled again.
    SELECT 4, 'publication_hold', k.brand_id, NULL, k.variant_id, k.id, k.intent_id, 1
    FROM packages k WHERE k.publishes AND k.current AND k.intent_status = 'held'
    UNION ALL
    -- A due TikTok package to upload by hand and record.
    SELECT 5, 'manual_upload', i.brand_id, iv.campaign_id, iv.variant_id, i.package_id, i.id, 1
    FROM mine
    JOIN publication_intents i ON i.brand_id = mine.brand_id AND i.status = 'upload_ready'
    JOIN intent_variants iv ON iv.intent_id = i.id
    WHERE mine.publishes
    UNION ALL
    -- Approved (or Approval waived), on a connected Instagram or a manual TikTok account, and never scheduled, cancelled or refused by the channel. An
    -- expired token does not hide it: the person has to reconnect the account, not be told there is nothing to do.
    SELECT 6, 'package_to_schedule', k.brand_id, NULL, k.variant_id, k.id, NULL, 1
    FROM packages k
    WHERE k.publishes AND k.current AND k.status = 'submitted' AND k.deliverable
      AND (NOT k.approval_required OR k.approved AND NOT k.revised)
      AND (k.intent_status IS NULL OR k.intent_status IN ('failed', 'cancelled'))
    UNION ALL
    -- A Revision Request no newer version answers.
    SELECT 7, 'revision_requested', k.brand_id, NULL, k.variant_id, k.id, NULL, 1
    FROM packages k WHERE k.edits AND k.current AND k.status = 'submitted' AND k.revised
    UNION ALL
    SELECT 8, 'package_to_submit', k.brand_id, NULL, k.variant_id, k.id, NULL, 1
    FROM packages k WHERE k.edits AND k.current AND k.status = 'draft'
    UNION ALL
    -- Per Variant, the Shots of its latest Storyboard Version, when locked, with a PASS video Take and no Selected Take.
    SELECT 9, 'take_to_select', sv.brand_id, NULL, sv.variant_id, NULL, NULL, count(*)
    FROM mine
    JOIN storyboard_versions sv ON sv.brand_id = mine.brand_id AND sv.locked_at IS NOT NULL
    JOIN storyboard_shots ss ON ss.storyboard_version_id = sv.id
    WHERE mine.storyboards
      AND sv.version = (SELECT max(x.version) FROM storyboard_versions x WHERE x.variant_id = sv.variant_id)
      AND NOT EXISTS (SELECT 1 FROM selected_takes st WHERE st.storyboard_version_id = sv.id AND st.shot_id = ss.shot_id)
      AND EXISTS (SELECT 1 FROM takes t JOIN take_reviews r ON r.take_id = t.id AND r.result = 'PASS' WHERE t.shot_id = ss.shot_id AND t.kind = 'video')
    GROUP BY sv.brand_id, sv.variant_id
    UNION ALL
    SELECT 10, 'campaign_without_storyboard', c.brand_id, c.id, NULL, NULL, NULL, 1
    FROM mine
    JOIN campaigns c ON c.brand_id = mine.brand_id
    WHERE mine.storyboards AND NOT EXISTS (SELECT 1 FROM ads x WHERE x.campaign_id = c.id)
)
SELECT h.kind::text AS kind, h.amount::int AS amount, h.brand_id, b.name AS brand_name, ca.id AS campaign_id, ca.name AS campaign_name,
       COALESCE(ad.id, 0)::bigint AS ad_id, COALESCE(ad.core_message, '')::text AS core_message,
       COALESCE(var.id, 0)::bigint AS variant_id, COALESCE(var.position, 0)::int AS variant_position,
       COALESCE(h.package_id, 0)::bigint AS package_id, COALESCE(h.intent_id, 0)::bigint AS intent_id,
       COALESCE(a.channel, '')::text AS channel, COALESCE(a.handle, '')::text AS account_handle
FROM handoffs h
JOIN brands b ON b.id = h.brand_id
LEFT JOIN variants var ON var.id = h.variant_id AND var.brand_id = h.brand_id
LEFT JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = h.brand_id
JOIN campaigns ca ON ca.id = COALESCE(h.campaign_id, ad.campaign_id) AND ca.brand_id = h.brand_id
LEFT JOIN publication_packages p ON p.id = h.package_id AND p.brand_id = h.brand_id
LEFT JOIN brand_accounts a ON a.id = p.account_id AND a.brand_id = h.brand_id
ORDER BY h.urgency, COALESCE(h.intent_id, h.package_id, h.variant_id, h.campaign_id) DESC
LIMIT 200;
