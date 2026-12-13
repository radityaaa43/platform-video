# Platform Video Marketing AI

A platform where one **Agency** produces, approves, publishes and measures UGC-style ad videos with synthetic **Characters** for the **Brands** owned by its **Clients**.

## Organization

**Agency**:
The marketing company that operates the platform and produces videos for **Clients**. One installation serves one Agency.
_Avoid_: tenant, workspace, organisasi

**Client**:
A company that pays the **Agency** for video production and owns one or more **Brands**.
_Avoid_: customer, akun, pelanggan

**Brand**:
A brand owned by a **Client** that has products, **Approved Claims**, a **Brand Mandate** and social media accounts. One Brand can belong to several **Product Categories**.
_Avoid_: merchant, label

**Product Category**:
A group of similar products in a flat list managed by the **Agency**; the basis for **Usage Grant** exclusivity between competing **Brands**. A conflict occurs only within the same category and overlapping periods.
_Avoid_: niche, vertical, segmen

**Brand Mandate**:
Versioned rules for a **Brand** covering whether Brand **Approval** is required, the **Approval Policy**, authorized **Brand Approvers** and **Publishers**, **Segregation of Duties**, **Generation Limit** and **Brand Budget**. A **Campaign** can set its own budget allocation within that limit.
_Avoid_: kebijakan brand, SLA, kontrak

**Approval Policy**:
A rule in the **Brand Mandate** that determines whether **Approval** from any one **Brand Approver** is sufficient (ANY, default) or from all required ones (ALL).
_Avoid_: quorum, approval rule

**Segregation of Duties**:
An optional rule in the **Brand Mandate** that forbids the creator of a **Take** from being the **QC Reviewer** of that **Take**.
_Avoid_: four-eyes, maker-checker

**Brand Assignment**:
The assignment of a user to one **Brand** with a specific role; the sole basis for access to that **Brand**'s materials.
_Avoid_: membership, akses brand

**Invitation**:
A single-use, expiring offer for one email address to join with a specific **Brand Assignment**; the only way a person gains access. It can be revoked before it is accepted.
_Avoid_: signup, registration, undangan terbuka

**Brand Budget**:
The cost limit for **Provider** and external production costs for one **Brand**; the single source of truth referenced by the **Brand Mandate**.
_Avoid_: pagu brand, limit

**Campaign Budget**:
An allocation from the **Brand Budget** for one **Campaign**; it cannot exceed the remaining **Brand Budget**.
_Avoid_: pagu kampanye

**Budget Override**:
A recorded approval to increase a **Campaign Budget** by reallocating from the remaining **Brand Budget**, granted by the **Account Manager**; if the **Brand Budget** is insufficient, only the **Agency Admin** can raise it, and the job is held until that happens.
_Avoid_: top-up, tambah pagu

**Generation Limit**:
The limit on the number of generation attempts per **Shot** by step type, configured in the **Brand Mandate** (default: 2–4 stills, 2 takes for a **Talking Shot**, 2 rounds of action correction). Failed attempts count; changing the **Production Route** does not reset it.
_Avoid_: kuota take, retry limit

**Generation Limit Override**:
A recorded approval for additional attempts after the **Generation Limit** is reached; separate from **Budget Override** even though it uses the same approval flow.
_Avoid_: extra take, bypass

**Agency Overhead Budget**:
The **Agency** budget for costs that do not belong to one **Brand**: Agency-owned **Characters**, **Provider** experiments, and shared assets.
_Avoid_: biaya umum, overhead

**Cost Entry**:
One record of actual cost with exactly one cost owner (**Agency Overhead Budget**, **Brand Budget** or **Campaign Budget**). The cost of a shared **Shot** is recorded once; allocation per **Variant** is only a report view.
_Avoid_: transaksi, tagihan, charge

## Roles

**Agency Admin**:
**Agency** staff who configure the **Client** and **Brand** structure, users, **Invitations**, **Brand Assignments**, **Product Categories**, **Providers**, policies and budgets across the **Agency**. Opening a **Brand**'s production material still requires their own **Brand Assignment**.
_Avoid_: superadmin, owner

**Account Manager**:
**Agency** staff who create **Clients**, **Brands** and **Campaigns**, and own the brief, the budget cap and the number of promised **Deliverables**. They work only in **Brands** where they hold a **Brand Assignment**; creating a **Brand** gives them one.
_Avoid_: AM, PIC, project manager

**Editor**:
**Agency** staff who build storyboards, run generation, choose the **Selected Take** and assemble videos.
_Avoid_: kreator, produser, operator

**QC Reviewer**:
**Agency** staff who perform **Take QC** and **Final Video QC**.
_Avoid_: reviewer, reviewer internal

**Brand Approver**:
A **Brand** representative authorized by the **Brand Mandate** to approve or request revisions to a **Publication Package**.
_Avoid_: reviewer, brand reviewer, reviewer klien, PIC klien

**Client Viewer**:
A **Client**-side user with read-only access to the **Brands** assigned through **Brand Assignment**: Campaigns, shared materials, **Deliverable** status and performance reports, without vendor costs or internal **Agency** notes.
_Avoid_: client admin, direktur, stakeholder

**Panel Rater**:
A rater independent of the production process who gives scores in a **Naturalness Evaluation** without knowing which videos were made by AI.
_Avoid_: reviewer, juri, tester

**Publisher**:
**Agency** staff authorized by the **Brand Mandate** to schedule and publish approved **Publication Packages**.
_Avoid_: social media admin, poster

## Character and assets

**Character**:
A synthetic persona (face and voice) that appears as the presenter in videos. Owned exclusively by one **Brand**, or owned by the **Agency** and used through a **Usage Grant**.
_Avoid_: avatar, model, AI influencer

**Character Version**:
A locked snapshot of a **Character**'s master portrait and angle references. A **Campaign** pins one Character Version; updates happen only explicitly.
_Avoid_: revisi karakter, karakter terbaru

**Voice**:
A synthetic voice used by a **Character**, with its own versions and usage rights.
_Avoid_: TTS, voice ID, speaker

**Voice Version**:
A locked snapshot of a **Voice**. One **Character Version** has one default Voice Version per language; Voice usage rights are managed separately from face rights.
_Avoid_: suara terbaru

**Product**:
A product line owned by a **Brand** (for example Rose Lipstick) consisting of one or more **SKUs**.
_Avoid_: item, barang, lini

**SKU**:
A sellable variant of a **Product** (for example Rose 02) with its own **Product Reference Pack**. Every **Shot** that shows the product references one SKU and its asset version.
_Avoid_: varian produk, shade, item

**Product Reference Pack**:
A versioned set of photos, official labels, footage, swatches and specifications owned by one **SKU**; the source of truth for shape, colour, size and logo during generation.
_Avoid_: aset produk, referensi

**Usage Grant**:
A permission for a **Brand** to use a **Character**, **Voice** or other licensed asset within a defined scope and period. Face and **Voice** permissions are independently revocable, and **Character** exclusivity applies by **Product Category**.
_Avoid_: lisensi, kontrak karakter

**Approved Claim**:
A structured, versioned product claim owned by a **Brand**, scoped to the whole **Brand**, one or several **Products**, or specific **SKUs**, with supporting sources and a validity period. Referenced explicitly by the script; only these claims may be spoken, and a **Character** never gives a personal-experience testimonial.
_Avoid_: klaim, testimoni, tagline

## Creative structure

**Campaign**:
A **Brand**'s marketing objective with a brief, audience, channels, deadline and cost cap.
_Avoid_: proyek, job, order

**Ad**:
One creative concept and base script within a **Campaign**.
_Avoid_: concept, creative, konten

**Variant**:
A variation of an **Ad** in hook, CTA or creative approach.
_Avoid_: versi, A/B, turunan

**Deliverable**:
A **Variant** with at least one **Publication Package** that has passed QC and satisfied the applicable **Brand Mandate**, including any required **Approval**. One **Variant** that runs on several channels still counts as one.
_Avoid_: video jadi, output, konten

**Storyboard Version**:
A snapshot of a **Variant**'s **Shot** order, script and configuration. A draft may be changed; a snapshot already used for rendering may not be changed.
_Avoid_: storyboard final, shot list

**Shot**:
A scene unit owned by an **Ad**, with its own duration, visuals, dialogue or voice-over, and **Production Route**. It can be referenced by the **Storyboard Versions** of several **Variants**. Its creative specification is never changed: a change to dialogue, action or visuals creates a new Shot recorded as a fork of the original Shot, whereas a change to trim, order or **Selected Take** does not change the Shot.
_Avoid_: scene, klip, segmen

**Talking Shot**:
A **Shot** in which a presenter speaks to camera. An AI **Character** uses audio generated first from a locked **Voice Version**, while the Real Footage fallback uses the licensed actor’s own voice.
_Avoid_: talking head, lip-sync shot, avatar shot

**Take**:
One generation result or media import for a **Shot**. One **Shot** has many Takes; a Take is never overwritten.
_Avoid_: kandidat, output, render

**Selected Take**:
The **Take** chosen for a **Shot** in one **Storyboard Version**. During production a **Shot** may not have one yet; when ready for assembly it must have exactly one.
_Avoid_: take final, pemenang

**Render Job**:
One paid generation request to a **Provider** to produce one **Take**, with an input snapshot, budget reservation, external job ID, status and actual cost. An uncertain status is reconciled before the next attempt.
_Avoid_: task, request, generation

**Production Route**:
How a **Shot** is produced: Full-AI, Hybrid, Real Footage or Motion Transfer. Chosen per **Shot**, not per video.
_Avoid_: mode, pipeline, jalur render

**Selective Regeneration**:
Producing new **Takes** for selected **Shots** with unchanged creative specifications, without changing other **Shots** or existing **Video Versions**.
_Avoid_: re-render, regenerate all

**Provider**:
An external service or model that performs one generation step (image, voice, talking video, motion). It can be replaced without changing the production workflow.
_Avoid_: vendor, engine

## Release

**Video Version**:
An unchangeable video with its checksum and provenance, based on one **Storyboard Version**. It comes from auto-assembly (with a manifest of **Selected Takes**, audio and subtitles) or from an **External Finish**.
_Avoid_: render final, export, master

**External Finish**:
A **Video Version** finished in an editor outside the platform, which references its base **Storyboard Version** and declares additional assets and **Approved Claims**. Its content is not assumed to be identical to the base manifest.
_Avoid_: manual edit, upload ulang

**Publication Package**:
A **Video Version** together with caption, cover, **AI Disclosure**, account and target channel. The unit that is approved and scheduled.
_Avoid_: post, konten, paket upload

**Approval**:
A recorded decision on one **Publication Package** according to the **Brand Mandate** in force at that time. A material change to the package requires a new Approval.
_Avoid_: sign-off, ACC

**Revision Request**:
A **Brand Approver** decision that returns a **Publication Package** for revision and blocks its publication, regardless of the **Approval Policy**.
_Avoid_: reject, tolak, changes requested

**Publication Intent**:
A plan to publish one **Publication Package** to one account and channel at a specific time. Published via API or manually by the **Publisher**; the two statuses are distinguished.
_Avoid_: post, jadwal, upload, tayang

**Publication Hold**:
A block on a **Publication Intent** not yet sent because one of its dependencies is no longer valid: an **Approved Claim** is revoked, a **Usage Grant** expires, an **Approval** is withdrawn, or a critical QC failure is found.
_Avoid_: unschedule, pause

**Purge**:
The authorized and recorded permanent deletion of a version's media files, according to the retention policy, without deleting the minimum record (ID, checksum, **Cost Entry**, **Approval**, audit). A version has status Available, Purge Pending or Purged.
_Avoid_: delete, hapus, cleanup

**Takedown Task**:
A manual task for the **Publisher** to take down material already live, for the same reasons as a **Publication Hold**. The platform never deletes automatically.
_Avoid_: delete, unpublish, auto-takedown

## Quality and compliance

**Take QC**:
A PASS/FAIL check of one **Take**: identity, motion, lip-sync, product accuracy and artifacts.
_Avoid_: review, cek kualitas

**Final Video QC**:
A PASS/FAIL check of a **Video Version** and **Publication Package**: continuity, audio, subtitles, CTA, **AI Disclosure**, claims and export specifications.
_Avoid_: review akhir, final check

**Naturalness Evaluation**:
A periodic, blind assessment of a sample of videos by **Panel Raters**, at least three per video, on a 1–5 scale, mixed with consented human recordings as a control. Not a gate for every video; it becomes a gate when replacing a **Provider** or enabling a new **Production Route**.
_Avoid_: realism score, uji 99%

**Natural**:
The status of a video that scores 4 or 5 from at least two **Panel Raters** and passes all critical aspects.
_Avoid_: realistik, lolos realisme

**Human-like Rate**:
The percentage of sampled AI videos rated **Natural** in a valid **Naturalness Evaluation**, excluding human controls. The 99% target is a quality ambition, not a proven claim.
_Avoid_: "99% realistik", tingkat realisme

**Cost per Accepted Second**:
The total cost of attempts, including rejected **Takes**, divided by the unique duration of clips that pass. If no clip passes, it is reported as a failure, not a number.
_Avoid_: biaya per video, biaya per output

**AI Disclosure**:
A marker that a video was made with AI, applied according to the distribution channel's rules and the **Brand**'s needs.
_Avoid_: watermark, label AI
