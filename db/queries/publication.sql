-- name: ListBrandAccounts :many
SELECT a.id, a.channel, a.handle, a.mode, a.created_at, c.token_expires_at
FROM brand_accounts a
LEFT JOIN brand_account_connections c ON c.account_id = a.id AND c.brand_id = a.brand_id
WHERE a.brand_id = @brand_id ORDER BY a.channel, lower(a.handle), a.id;

-- name: InsertBrandAccount :one
-- A unique violation (the same channel and handle, whatever the case) is the caller's "already recorded".
INSERT INTO brand_accounts (brand_id, channel, handle, mode, created_by) VALUES (@brand_id, @channel, @handle, @mode, @created_by)
RETURNING id, created_at;

-- name: CreatePackagesForVideoVersion :many
-- One package, with its first draft version, for every account of the Brand that has none for this Video Version yet.
-- Runs in the transaction that records the PASS, so the packages exist exactly when the decision does.
WITH new_packages AS (
    INSERT INTO publication_packages (brand_id, video_version_id, account_id)
    SELECT a.brand_id, @video_version_id, a.id FROM brand_accounts a WHERE a.brand_id = @brand_id
    ON CONFLICT (video_version_id, account_id) DO NOTHING
    RETURNING id, brand_id, account_id
), new_versions AS (
    INSERT INTO publication_package_versions (brand_id, package_id, version, status, created_by)
    SELECT brand_id, id, 1, 'draft', @created_by FROM new_packages
    RETURNING id, package_id
)
SELECT p.id AS package_id, v.id AS version_id, p.account_id
FROM new_packages p JOIN new_versions v ON v.package_id = p.id
ORDER BY p.id;

-- name: ListPublicationPackages :many
-- The newest version of each package of the Brand, newest package first, with the account and the Variant it is of. Narrowed
-- to one Storyboard Version (a Variant's packages) or to one package when asked. intent_status is the live Publication Intent
-- of that version, else its newest, '' without one. shortcut: the first 200, no paging; page it when a Brand outgrows that.
SELECT p.id, p.video_version_id, vv.version AS video_version_number, vv.duration_ms, vv.storyboard_version_id,
       a.id AS account_id, a.channel, a.handle, a.mode,
       var.id AS variant_id, var.position AS variant_position, ad.id AS ad_id, ad.core_message, ca.id AS campaign_id, ca.name AS campaign_name,
       pv.id AS version_id, pv.version, pv.status, pv.caption, pv.caption_source, pv.cover_ms, pv.ai_disclosure, pv.created_at, pv.submitted_at,
       m.version AS mandate_version, m.approval_and_qc_required, m.approval_policy,
       COALESCE((SELECT i.status FROM publication_intents i WHERE i.package_id = p.id AND i.brand_id = p.brand_id AND i.package_version_id = pv.id
                 ORDER BY (i.status IN ('held', 'failed', 'cancelled')), i.id DESC LIMIT 1), '')::text AS intent_status
FROM publication_packages p
JOIN LATERAL (
    SELECT x.id, x.version, x.status, x.caption, x.caption_source, x.cover_ms, x.ai_disclosure, x.created_at, x.submitted_at, x.mandate_id
    FROM publication_package_versions x WHERE x.package_id = p.id AND x.brand_id = p.brand_id ORDER BY x.version DESC LIMIT 1
) pv ON true
LEFT JOIN brand_mandate_versions m ON m.id = pv.mandate_id AND m.brand_id = p.brand_id
JOIN brand_accounts a ON a.id = p.account_id AND a.brand_id = p.brand_id
JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id AND sv.brand_id = vv.brand_id
JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id
JOIN campaigns ca ON ca.id = ad.campaign_id AND ca.brand_id = ad.brand_id
WHERE p.brand_id = @brand_id
  AND (sqlc.narg('storyboard_version_id')::bigint IS NULL OR vv.storyboard_version_id = sqlc.narg('storyboard_version_id'))
  AND (sqlc.narg('package_id')::bigint IS NULL OR p.id = sqlc.narg('package_id'))
ORDER BY p.id DESC
LIMIT 200;

-- name: ListVariantPackageStatuses :many
-- Every submitted package version of the given Ads' Variants with its approval state and intent_status, as ListPublicationPackages
-- reads them. current marks what the Variant waits on now: the newest submitted version of a package of its newest packaged Video
-- Version. The older ones are listed because deliverable_variants counts a Variant once any of them was approved.
SELECT var.id AS variant_id,
       (NOT EXISTS (SELECT 1 FROM publication_package_versions n WHERE n.package_id = p.id AND n.brand_id = p.brand_id AND n.status = 'submitted' AND n.version > pv.version)
        AND vv.id = max(vv.id) OVER (PARTITION BY var.id))::boolean AS current,
       (CASE WHEN NOT m.approval_and_qc_required THEN 'not_required'
             WHEN EXISTS (SELECT 1 FROM package_approvals a WHERE a.package_version_id = pv.id AND a.brand_id = pv.brand_id AND a.decision = 'revision_requested') THEN 'revision_requested'
             WHEN EXISTS (SELECT 1 FROM package_approvals a WHERE a.package_version_id = pv.id AND a.brand_id = pv.brand_id AND a.completes) THEN 'approved'
             ELSE 'pending' END)::text AS approval,
       COALESCE((SELECT i.status FROM publication_intents i WHERE i.package_id = p.id AND i.brand_id = p.brand_id AND i.package_version_id = pv.id
                 ORDER BY (i.status IN ('held', 'failed', 'cancelled')), i.id DESC LIMIT 1), '')::text AS intent_status
FROM variants var
JOIN storyboard_versions sv ON sv.variant_id = var.id AND sv.brand_id = var.brand_id
JOIN video_versions vv ON vv.storyboard_version_id = sv.id AND vv.brand_id = sv.brand_id
JOIN publication_packages p ON p.video_version_id = vv.id AND p.brand_id = vv.brand_id
JOIN publication_package_versions pv ON pv.package_id = p.id AND pv.brand_id = p.brand_id AND pv.status = 'submitted'
JOIN brand_mandate_versions m ON m.id = pv.mandate_id AND m.brand_id = pv.brand_id
WHERE var.brand_id = @brand_id AND var.ad_id = ANY(@ad_ids::bigint[]);

-- name: ListPackageClaims :many
-- The Approved Claims the given package versions cite, with the text of the Claim version each cited.
SELECT c.package_version_id, c.claim_id, c.claim_version, cv.text
FROM publication_package_claims c
JOIN approved_claim_versions cv ON cv.claim_id = c.claim_id AND cv.version = c.claim_version
WHERE c.brand_id = @brand_id AND c.package_version_id = ANY(@version_ids::bigint[])
ORDER BY c.package_version_id, c.claim_id;

-- name: LockPackage :one
-- Serialises the changes of one package: a draft edit, a submit, the next version.
SELECT p.id, vv.duration_ms, vv.storyboard_version_id
FROM publication_packages p JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
WHERE p.id = @id AND p.brand_id = @brand_id
FOR UPDATE OF p;

-- name: LockVideoPackages :many
-- Locks the named packages of one Video Version in id order. Fewer rows than ids: one is not a package of this video.
SELECT id FROM publication_packages
WHERE brand_id = @brand_id AND video_version_id = @video_version_id AND id = ANY(@ids::bigint[])
ORDER BY id FOR UPDATE;

-- name: GetNewestPackageVersion :one
SELECT id, version, status, caption, caption_source, cover_ms FROM publication_package_versions
WHERE package_id = @package_id AND brand_id = @brand_id ORDER BY version DESC LIMIT 1;

-- name: UpdateDraftPackageVersion :execrows
-- Only a draft changes; a submitted version matches no row.
UPDATE publication_package_versions SET caption = @caption, caption_source = @caption_source, cover_ms = @cover_ms
WHERE id = @id AND brand_id = @brand_id AND status = 'draft';

-- name: InsertNextPackageVersion :one
-- The draft that follows a submitted version; the caller holds LockPackage.
INSERT INTO publication_package_versions (brand_id, package_id, version, status, caption, caption_source, cover_ms, created_by)
SELECT @brand_id, @package_id, COALESCE(max(version), 0) + 1, 'draft', @caption, @caption_source, @cover_ms, @created_by
FROM publication_package_versions WHERE package_id = @package_id
RETURNING id, version;

-- name: DeletePackageClaims :exec
-- Only a draft's citations are replaced.
DELETE FROM publication_package_claims c
USING publication_package_versions v
WHERE c.package_version_id = @version_id AND c.brand_id = @brand_id AND v.id = c.package_version_id AND v.brand_id = c.brand_id AND v.status = 'draft';

-- name: InsertPackageClaim :exec
INSERT INTO publication_package_claims (package_version_id, brand_id, claim_id, claim_version) VALUES (@package_version_id, @brand_id, @claim_id, @claim_version);

-- name: SubmitPackageVersion :execrows
-- Records the mandate version in force, which fixes the Approval Policy of this version for good.
UPDATE publication_package_versions SET status = 'submitted', submitted_by = @submitted_by, submitted_at = now(), mandate_id = @mandate_id
WHERE id = @id AND brand_id = @brand_id AND status = 'draft';

-- name: GetPackageCaptionContext :one
-- What a caption is drafted from: the channel, the brief's language, tone and CTA, the Ad's core message, and the Storyboard
-- Version whose SKUs the cited Claims must cover.
SELECT pv.id, pv.package_id, pv.status, a.channel, ca.id AS campaign_id, ca.language, ca.tone, ca.cta, ad.core_message, vv.storyboard_version_id, vv.duration_ms
FROM publication_package_versions pv
JOIN publication_packages p ON p.id = pv.package_id AND p.brand_id = pv.brand_id
JOIN brand_accounts a ON a.id = p.account_id AND a.brand_id = p.brand_id
JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id AND sv.brand_id = vv.brand_id
JOIN variants var ON var.id = sv.variant_id AND var.brand_id = sv.brand_id
JOIN ads ad ON ad.id = var.ad_id AND ad.brand_id = var.brand_id
JOIN campaigns ca ON ca.id = ad.campaign_id AND ca.brand_id = ad.brand_id
WHERE pv.id = @id AND pv.brand_id = @brand_id;

-- name: InsertCaptionDraft :one
-- Committed before the Provider is called, so a paid call always has its row. No row comes back while another draft of the
-- version is still in flight (a row left pending by a crash stops counting after ten minutes), so one version has one paid call at a time.
INSERT INTO caption_drafts (brand_id, package_version_id, status, provider, estimated_cost_micros, created_by)
SELECT @brand_id, @package_version_id, 'pending', @provider, @estimated_cost_micros, @created_by
WHERE NOT EXISTS (
    SELECT 1 FROM caption_drafts
    WHERE package_version_id = @package_version_id AND status = 'pending' AND created_at > now() - interval '10 minutes'
)
RETURNING id;

-- name: CompleteCaptionDraft :exec
-- The Provider answered and charged: keep the actual cost whatever happens to the caption next.
UPDATE caption_drafts SET model = @model, actual_cost_micros = @actual_cost_micros, cost_source = @cost_source WHERE id = @id AND brand_id = @brand_id;

-- name: FailCaptionDraft :exec
UPDATE caption_drafts SET status = 'failed', failure_code = @failure_code WHERE id = @id AND brand_id = @brand_id AND status = 'pending';

-- name: SucceedCaptionDraft :exec
UPDATE caption_drafts SET status = 'succeeded' WHERE id = @id AND brand_id = @brand_id AND status = 'pending';

-- name: GetNewestVersionApproval :one
-- The newest version of a package with the mandate version it was submitted under (NULL for a draft).
SELECT pv.id, pv.version, pv.status, pv.mandate_id, m.version AS mandate_version, m.approval_and_qc_required, m.approval_policy
FROM publication_package_versions pv
LEFT JOIN brand_mandate_versions m ON m.id = pv.mandate_id AND m.brand_id = pv.brand_id
WHERE pv.package_id = @package_id AND pv.brand_id = @brand_id
ORDER BY pv.version DESC LIMIT 1;

-- name: ListDecidingApprovers :many
-- The people who may decide today: authorized as Brand Approver by the mandate in force, still active, and still holding the
-- Brand Approver assignment. A person who lost the role stays in an old mandate version but no longer counts.
SELECT a.user_id
FROM brand_mandate_authorized a
JOIN users u ON u.id = a.user_id AND u.disabled_at IS NULL
JOIN brand_assignments s ON s.user_id = a.user_id AND s.brand_id = @brand_id AND s.role = 'brand_approver'
WHERE a.role = 'brand_approver'
  AND a.mandate_id = (SELECT id FROM brand_mandate_versions WHERE brand_id = @brand_id ORDER BY version DESC LIMIT 1)
ORDER BY a.user_id;

-- name: ListPackageDecisions :many
-- Every decision on the given package versions, oldest first.
SELECT d.id, d.package_version_id, d.approver_id, u.email AS approver, m.version AS mandate_version, d.decision, d.comment, d.completes, d.decided_at
FROM package_approvals d
JOIN users u ON u.id = d.approver_id
JOIN brand_mandate_versions m ON m.id = d.mandate_id AND m.brand_id = d.brand_id
WHERE d.brand_id = @brand_id AND d.package_version_id = ANY(@version_ids::bigint[])
ORDER BY d.package_version_id, d.decided_at, d.id;

-- name: InsertPackageApproval :one
-- A decision is inserted and never updated. A unique violation is the same person deciding the same version twice.
INSERT INTO package_approvals (brand_id, package_version_id, approver_id, mandate_id, decision, comment, completes)
VALUES (@brand_id, @package_version_id, @approver_id, @mandate_id, @decision, @comment, @completes)
RETURNING id;

-- name: GetPackageVideo :one
-- Where the video of a package is stored, for the people who may see the package.
SELECT vv.uri, vv.subtitles_uri, vv.srt_uri, vv.size_bytes, vv.purge_state
FROM publication_packages p JOIN video_versions vv ON vv.id = p.video_version_id AND vv.brand_id = p.brand_id
WHERE p.id = @id AND p.brand_id = @brand_id;

-- name: ListScriptLines :many
-- What is said in a Storyboard Version, in order: the script a Brand Approver reads inside the package.
SELECT ss.position, s.role, s.dialogue
FROM storyboard_shots ss JOIN shots s ON s.id = ss.shot_id AND s.brand_id = ss.brand_id
WHERE ss.storyboard_version_id = @version_id AND ss.brand_id = @brand_id AND btrim(s.dialogue) <> ''
ORDER BY ss.position;
