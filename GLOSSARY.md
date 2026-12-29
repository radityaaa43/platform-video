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
Versioned rules for a **Brand** covering whether Brand **Approval** and human QC are required (when waived, **Automated QC** decides and packages publish without a **Brand Approver**), the **Approval Policy**, authorized **Brand Approvers** and **Publishers**, **Segregation of Duties**, **Generation Limit** and **Auto Publication**.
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

**Generation Limit**:
The limit on the number of generation attempts per **Shot** by step type, configured in the **Brand Mandate** (default: 2–4 stills, 2 takes for a **Talking Shot**, 2 rounds of action correction). Failed attempts count; changing the **Production Route** does not reset it. When it is reached the **Shot** stops and the **Editor** is notified.
_Avoid_: kuota take, retry limit

**Generation Limit Override**:
Additional attempts granted by an **Editor** after the **Generation Limit** is reached; recorded in the audit trail, with no approval step.
_Avoid_: extra take, bypass

**Agency Overhead**:
Costs that do not belong to one **Brand**: Agency-owned **Characters**, **Provider** experiments, and shared assets.
_Avoid_: biaya umum

**Cost Entry**:
One record of actual cost, attributed either to **Agency Overhead** or to one **Brand** (and, where it applies, one **Campaign** and **Variant**). Costs are information only: their totals per **Client**, **Brand**, **Campaign** and video are shown to the **Agency Admin** only, never to other **Agency** staff, **Brand Approvers** or **Client Viewers**, and never block work or require approval. The cost of a shared **Shot** is recorded once; allocation per **Variant** is only a report view.
_Avoid_: transaksi, tagihan, charge, budget, pagu

## Roles

**Agency Admin**:
**Agency** staff who configure the **Client** and **Brand** structure, users, **Invitations**, **Brand Assignments**, **Product Categories**, **Providers** and policies across the **Agency**. Opening a **Brand**'s production material still requires their own **Brand Assignment**.
_Avoid_: superadmin, owner

**Account Manager**:
**Agency** staff who create **Clients**, **Brands** and **Campaigns**, and own the brief and the number of promised **Deliverables**. They work only in **Brands** where they hold a **Brand Assignment**; creating a **Brand** gives them one.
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
_Avoid_: avatar, model, AI influencer, persona (persona is the description field of a Character, not a separate concept)

**Character Version**:
A locked snapshot of a **Character**'s subject (for example "woman" or "older man"), pronouns, physical description, master portrait and angle references, locked only after the Character acceptance gate passes: realistic skin texture, reference angles, a test in at least two **Scenes** (for an **Agency**-owned **Character**, two different settings, because the Agency has no Scenes), a saved **Voice Version** of the same owner and a lip-sync test. A **Campaign** pins one Character Version as its default; a **Variant** may override it with another Character Version available to the same **Brand**. Updates happen only explicitly.
_Avoid_: revisi karakter, karakter terbaru

**Character Study**:
One immutable result generated in Studio while preparing a draft **Character Version**: a master portrait, an angle, a **Scene** test, a voice preview or a lip-sync test. An **Editor** may choose it as the master portrait, an angle, a **Voice Version** or evidence for the Character acceptance gate; imported files serve the same roles. A cross-scene Study (café, beach) can be the Scene test of an **Agency**-owned **Character** only.
_Avoid_: candidate, kandidat, draft image

**Voice**:
A synthetic voice used by a **Character**, with its own versions and usage rights.
_Avoid_: TTS, voice ID, speaker

**Voice Version**:
A locked snapshot of a **Voice**. One **Character Version** has one default Voice Version per language; Voice usage rights are managed separately from face rights.
_Avoid_: suara terbaru

**Scene**:
A versioned background reference owned by a **Brand** (for example a café, a podcast set or a street) used to compose the keyframes of a **Shot**. Each **Shot** references one Scene version.
_Avoid_: background, set, lokasi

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
A **Brand**'s marketing objective with a brief (goal, audience, channels, target duration, language, tone and CTA) and a deadline. It pins a default **Character Version** and a set of **SKUs** that its **Variants** inherit.
_Avoid_: proyek, job, order

**Ad**:
One core message within a **Campaign**, with the **Shots** its **Variants** share: product reveal, demonstration and result detail.
_Avoid_: concept, creative, konten

**Variant**:
A variation of an **Ad** in its hook and CTA **Shots**. Several Variants of one **Ad** can be generated at once; they share the **Campaign**'s default **Character Version** and **SKUs**, and their common **Shots** are charged once.
_Avoid_: versi, A/B, turunan

**Deliverable**:
A **Variant** with at least one **Publication Package** that has passed QC and satisfied the applicable **Brand Mandate**, including any required **Approval**. One **Variant** that runs on several channels still counts as one.
_Avoid_: video jadi, output, konten

**Storyboard Version**:
A snapshot of a **Variant**'s **Shot** order, script and configuration. A draft is written by an **Editor** or drafted by AI from the **Campaign** brief and **Approved Claims**; an **Editor** always locks it before any **Render Job**, and only when the total timeline meets the target duration, every **Shot** has its purpose, source assets, duration, audio mode and **Production Route**, and the script uses only **Approved Claims**. **Shot** durations are targets: the actual durations measured from the generated audio are recorded in the **Video Version** manifest without a new Storyboard Version. A draft may be changed; a snapshot already used for rendering may not be changed.
_Avoid_: storyboard final, shot list

**Shot**:
A scene unit owned by an **Ad**, with its own duration, visuals, dialogue or voice-over, and **Production Route**. It can be referenced by the **Storyboard Versions** of several **Variants**. Its creative specification is never changed: a change to dialogue, action or visuals creates a new Shot recorded as a fork of the original Shot, whereas a change to trim, order or **Selected Take** does not change the Shot.
_Avoid_: scene, klip, segmen

**Product State**:
The condition of the **SKU** in a **Shot**: closed, open or in use. Part of the **Shot**'s creative specification.
_Avoid_: kondisi kemasan, cap state

**Talking Shot**:
A **Shot** in which a presenter speaks to camera. An AI **Character** uses audio generated first from a locked **Voice Version**, while the Real Footage fallback uses the licensed actor’s own voice.
_Avoid_: talking head, lip-sync shot, avatar shot

**Take**:
One generation result or media import for a **Shot**: a keyframe still, audio, an action clip, a talking clip or imported footage. One **Shot** has many Takes; a Take is never overwritten.
_Avoid_: kandidat, output, render

**Selected Take**:
The **Take** chosen for a **Shot** in one **Storyboard Version**; choosing it there leaves the **Shot**'s Selected Take in every other **Storyboard Version** unchanged. During production a **Shot** may not have one yet; when ready for assembly it must have exactly one.
_Avoid_: take final, pemenang

**Render Job**:
One paid generation request to a **Provider** to produce one **Take** or one **Character Study**, with an input snapshot, the **Prompt Template** it used, cost estimate, external job ID, status and actual cost. An uncertain status is reconciled before the next attempt.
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

**Prompt Template**:
A versioned prompt from the Production SOP for one generation step, filled from the **Character Version**, **Shot**, **SKU** and **Scene**. Its structure and wording follow the SOP; only the subject, pronouns, product, action and setting change.
_Avoid_: resep prompt, prompt preset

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

**Brand Account**:
An account of a **Brand** on one channel (Instagram or TikTok), recorded by an **Account Manager**, or an Instagram account connected through its official login (OAuth) by an **Account Manager** or **Publisher**. Its mode is manual until it is connected; a connected account is mode api, holds an encrypted token that can be renewed or revoked, and returns to manual when revoked. Every **Video Version** that passes Final Video QC gets one draft **Publication Package** per **Brand Account**.
_Avoid_: profile, channel account

**Approval**:
A recorded decision on one **Publication Package** according to the **Brand Mandate** in force at that time. The **Brand Approver** sees the script and **Approved Claims** inside the package; scripts are not approved separately. A material change to the package requires a new Approval.
_Avoid_: sign-off, ACC

**Revision Request**:
A **Brand Approver** decision that returns a **Publication Package** for revision and blocks its publication, regardless of the **Approval Policy**.
_Avoid_: reject, tolak, changes requested

**Publication Intent**:
A plan to publish one **Publication Package** to one account and channel at a specific time. Created by a **Publisher**, or automatically under **Auto Publication**. Published via API or manually by the **Publisher**; the two statuses are distinguished.
_Avoid_: post, jadwal, upload, tayang

**Auto Publication**:
A **Brand Mandate** setting under which every **Publication Package** that has passed QC and any required **Approval** gets a **Publication Intent** and is sent without a person. Rights and **Approved Claims** are still revalidated before sending. A channel whose API is not yet available to the **Agency** (TikTok until its Direct Post audit is approved) receives an upload-ready package instead.
_Avoid_: auto post, autopilot

**Publication Hold**:
A block on a **Publication Intent** not yet sent because one of its dependencies is no longer valid: an **Approved Claim** is revoked, a **Usage Grant** expires, an **Approval** is withdrawn, or a critical QC failure is found.
_Avoid_: unschedule, pause

**Purge**:
The authorized and recorded permanent deletion of a version's media files (a Brand Purge: every media file of the Brand, **Character Studies** and music included), according to the retention policy, without deleting the minimum record (ID, checksum, **Cost Entry**, **Approval**, audit). A version has status Available, Purge Pending or Purged.
_Avoid_: delete, hapus, cleanup

**Purge Deadline**:
The latest moment the media file of a published **Video Version** must be **Purged**: 7 days after its first **Post** went live. A reminder, never an automatic deletion.
_Avoid_: expiry, auto-delete

**Retention Policy**:
How long a **Client**'s media is kept after its contract ends: the contract end date and a retention period in months. Once both have passed, the **Client**'s **Brands** become eligible for a whole-**Brand** **Purge**.
_Avoid_: TTL, data policy

**Takedown Task**:
A manual task for the **Publisher** to take down material already live, for the same reasons as a **Publication Hold**. The platform never deletes automatically.
_Avoid_: delete, unpublish, auto-takedown

**Post**:
A **Publication Intent** that is live on its channel and has a post ID. Its channel comes from its **Brand Account** and its **Variant** from its **Publication Package**. One **Variant** published twice is one **Deliverable** and two Posts.
_Avoid_: konten, upload, tayangan

**Metric Snapshot**:
One reading of one metric (views, likes, comments, shares, saves or completion rate) for one **Post** at one point in time, with its source (manual or API), measured time, sync time and, for a manual reading, who entered it. Never changed; a correction is a new Metric Snapshot. A metric that is not yet available is recorded as such and is never shown as zero.
_Avoid_: stats, insight, analytics data

**Performance Report**:
The in-app view of the latest **Metric Snapshots** in a chosen period for the **Posts** of one **Brand**, grouped by **Variant** and then channel. Values from different channels are never added together. An **Agency Admin** sees the reports of every **Brand**; everyone else sees only the reports of their assigned **Brands**. A report never shows cost.
_Avoid_: laporan, dashboard klien, analytics

## Quality and compliance

**Take QC**:
A PASS/FAIL check of one **Take**: identity, motion, lip-sync, product accuracy and artifacts. Made by a **QC Reviewer**, or by **Automated QC** when the **Brand Mandate** waives human QC.
_Avoid_: review, cek kualitas

**Final Video QC**:
A PASS/FAIL check of a **Video Version** and **Publication Package**: continuity, audio, subtitles, CTA, **AI Disclosure**, claims and export specifications. Made by a **QC Reviewer**, or by **Automated QC** when the **Brand Mandate** waives human QC.
_Avoid_: review akhir, final check

**Automated QC**:
A **Provider** that gives the PASS/FAIL of **Take QC** and **Final Video QC** when the **Brand Mandate** waives human QC. Only a PASS, human or automated, makes a **Take** eligible for assembly.
_Avoid_: AI QC, skip QC, auto-pass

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

## UI labels

The words the product UI shows for these terms, decided by the owner on 2026-12-23. Every other term keeps the wording the UI already uses: English for trade terms and roles (Client, Brand, Campaign, SKU, Shot, Take, Character, Voice, Scene, Editor), Indonesian where a label already exists (**Approval** is "Persetujuan"). Code, API names and docs always use the domain term, and _Avoid_ lists apply to them, not to these labels.

| Domain term | UI label | English gloss |
|---|---|---|
| **Brand Mandate** | Aturan persetujuan Brand | Brand approval rules |
| **Publication Package** | Paket posting | posting package |
| **Render Job** | Proses pembuatan | production process |
| Keyframe, still (a kind of **Take**) | Gambar awal Shot | the Shot's starting image |
| **Approved Claim** | Klaim yang disetujui | approved claim |
| **Usage Grant** | Izin pakai | permission to use |
| **Segregation of Duties** | Pemeriksa tidak boleh menilai hasilnya sendiri | reviewers may not judge their own work |
| **Production Route** | Cara produksi | way of producing |
| **Character Study** | Gambar uji Character | Character test image |
| **Publication Hold** | Posting ditahan | post on hold |
| **Takedown Task** | Posting harus diturunkan | post must be taken down |
| **Purge** | Hapus permanen | delete permanently |
| **Auto Publication** | Terbitkan otomatis | publish automatically |
| Published, live (a **Post**) | Tayang | live |
| PASS, FAIL (**Take QC**, **Final Video QC**) | Lulus, Gagal | passed, failed |
