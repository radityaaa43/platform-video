import { describe, expect, it } from "vitest";

import { auditActionLabel, auditDetail, holdReason, qcAspectLabel, refusal } from "@/messages";

// Every action the API records today (internal/**: audit.Record and the identity audit helper).
const recordedActions = [
  "access.denied", "auth.sign_in", "auth.sign_out", "brand.created", "brand_assignment.granted", "brand_assignment.revoked",
  "brand_assignment.self_assigned", "brand_mandate.changed", "campaign.created", "campaign.updated", "character.check_recorded", "character.created", "character.image_added", "character.studies_requested", "character.study_chosen", "character.study_voice_saved",
  "character.version_locked", "claim.created", "claim.revoked", "claim.versioned", "client.created", "client.renamed", "client.retention_policy_changed",
  "invitation.accepted", "invitation.created", "invitation.issued", "invitation.revoked", "product.created", "reference.downloaded",
  "reference.imported", "scene.created", "scene.version_created", "shot.duplicated", "shot.forked", "shot.limit_extended", "shot.removed", "shot.updated",
  "sku.created", "storyboard.created", "storyboard.draft_failed", "storyboard.locked", "storyboard.reordered", "take.imported",
  "take.qc_held", "take.reviewed", "take.selected", "usage_grant.created", "usage_grant.revoked", "user.agency_role_granted", "user.disabled",
  "video_version.assembled", "video_version.assembly_failed", "video_version.downloaded", "video_version.external_finish_uploaded",
  "video_version.qc_held", "video_version.reassembly_requested", "video_version.reviewed",
  "voice.created", "voice.version_locked",
  "brand_account.connected", "brand_account.renewed", "brand_account.revoked", "brand_account.recorded", "publication_package.caption_drafted", "publication_package.caption_failed", "publication_package.created",
  "publication_package.edited", "publication_package.submitted", "publication_package.versioned",
  "publication_package.approved", "publication_package.revision_requested",
  "publication_intent.scheduled", "publication_intent.send_started", "publication_intent.sent", "publication_intent.upload_ready", "manual_upload_proof.recorded", "publication_intent.published", "publication_intent.held",
  "publication_intent.failed", "publication_intent.uncertain", "publication_intent.reconciled", "publication_intent.retry_requested", "publication_intent.rescheduled", "publication_intent.cancelled",
  "takedown_task.created", "takedown_task.completed", "purge.started", "purge.completed",
];

describe("audit trail labels", () => {
  it("labels every recorded action in Indonesian, never by its code", () => {
    for (const action of recordedActions) expect(auditActionLabel(action), action).not.toMatch(/[._]/);
    expect(auditActionLabel("something.new")).toBe("Aktivitas lain");
  });
  it("says from when to when a schedule moved, in WIB", () => {
    expect(auditDetail("publication_intent.rescheduled", { from: "2026-12-14T10:00:00Z", scheduled_at: "2026-12-14T12:00:00Z" })).toMatch(/14 Des 2026.*17[.:]00 WIB.*14 Des 2026.*19[.:]00 WIB/);
  });

  it("describes an event as a sentence without ids, keys or routes", () => {
    expect(auditDetail("brand.created", { name: "Kopi Senja" })).toBe("Brand \u201cKopi Senja\u201d dibuat.");
    expect(auditDetail("invitation.created", { email: "tim@kopi.test", role: "editor" })).toBe("Undangan untuk tim@kopi.test sebagai Editor.");
    expect(auditDetail("brand_assignment.granted", { userId: "5", role: "qc_reviewer" })).toBe("Peran QC Reviewer diberikan.");
    expect(auditDetail("take.reviewed", { result: "FAIL", failed_aspects: "identity,lip_sync", shot_id: "9", kind: "human" })).toBe(
      "Take gagal QC pada Identitas, Sinkronisasi bibir.",
    );
    expect(auditDetail("video_version.reviewed", { result: "FAIL", failed_aspects: "cta,subtitles" })).toBe("Video Version gagal QC pada Ajakan bertindak, Subtitel.");
    expect(auditDetail("auth.sign_in", {})).toBe("");
  });

  it("describes the publication events as sentences", () => {
    expect(auditDetail("brand_account.recorded", { channel: "instagram", handle: "lumbung.oat", mode: "manual" })).toBe("Akun Instagram \u201c@lumbung.oat\u201d dicatat secara manual.");
    expect(auditDetail("brand_account.connected", { channel: "instagram", handle: "lumbung.oat", mode: "api" })).toBe("Akun Instagram \u201c@lumbung.oat\u201d disambungkan lewat API.");
    expect(auditDetail("brand_account.revoked", { channel: "instagram", handle: "lumbung.oat" })).toBe("Akses akun \u201c@lumbung.oat\u201d dicabut: kembali ke manual.");
    expect(auditDetail("publication_package.caption_drafted", { version: "1", provider: "fake", automatic: "true" })).toBe("Draf caption versi 1 dibuat AI setelah video lulus Final Video QC.");
    expect(auditDetail("publication_package.caption_failed", { code: "outcome_unknown" })).toBe("Hasil draf caption belum pasti; penyedia mungkin sudah memprosesnya.");
    expect(auditDetail("publication_package.versioned", { version: "2" })).toBe("Perubahan setelah pengajuan disimpan sebagai versi 2.");
    expect(auditDetail("publication_package.approved", { version: "1", mandateVersion: "2", completes: "true" })).toBe("Versi 1 disetujui menurut aturan persetujuan Brand versi 2, dan persetujuan sudah lengkap.");
    expect(auditDetail("publication_package.approved", { version: "1", mandateVersion: "2", completes: "false" })).toBe("Versi 1 disetujui menurut aturan persetujuan Brand versi 2, dan menunggu persetujuan lain.");
    expect(auditDetail("publication_package.revision_requested", { version: "1", mandateVersion: "2" })).toBe("Revisi diminta untuk versi 1 menurut aturan persetujuan Brand versi 2. Versi ini tertahan.");
  });

  it("reads a denied request as what was attempted, not the route", () => {
    const route = "/api/v1/brands/{brandID}/mandate";
    expect(auditDetail("access.denied", { route, method: "GET", status: "403" }, 15)).toBe("Mencoba membuka aturan persetujuan Brand di Brand ID 15 tanpa izin.");
    expect(auditDetail("access.denied", { route, method: "GET", status: "404" }, 77777)).toBe("Mencoba membuka aturan persetujuan Brand di Brand ID 77777, tetapi datanya tidak tersedia bagi akun ini.");
    expect(auditDetail("access.denied", { route: "/api/v1/brands/{brandID}/zzz", method: "POST", status: "403" })).toBe("Mencoba mengubah data Brand tanpa izin.");
  });

  it("gives every recorded action a detail that holds no raw key", () => {
    const meta = { name: "N", email: "a@b.test", role: "editor", route: "/api/v1/brands/{brandID}/products", method: "GET", status: "403", version: "1", previousVersion: "1", mandateVersion: "2", completes: "true", mode: "ai", variants: "2", step: "action", check: "lip_sync", assetKind: "voice", scope: "video_version", objects: "3" };
    for (const action of recordedActions) expect(auditDetail(action, meta), action).not.toMatch(/\{|\/api|_id|undefined|#\d/);
  });
});

describe("QC aspect labels", () => {
  it("are Indonesian, with English only for the terms GLOSSARY.md defines", () => {
    expect(Object.values(qcAspectLabel)).toEqual([
      "Identitas", "Anatomi", "Kontak fisik", "Warna dan logo SKU", "Klaim", "Hak pakai", "Sinkronisasi bibir",
      "Kontinuitas", "Audio", "Subtitel", "Ajakan bertindak", "AI Disclosure", "Spesifikasi ekspor",
    ]);
  });
});

describe("refusal", () => {
  it("blames the field when the input is wrong", () => {
    expect(refusal("name_taken", "name")).toEqual({ error: "Nama ini sudah dipakai. Gunakan nama lain.", field: "name" });
    expect(refusal("invalid_input", "name", "Isi nama.")).toEqual({ error: "Isi nama.", field: "name" });
  });

  it("leaves a valid field alone when the server, the connection or the access failed", () => {
    for (const code of ["internal_error", "connection_lost", "forbidden", "not_found", undefined]) expect(refusal(code, "name")).not.toHaveProperty("field");
  });
});

describe("hold reasons", () => {
  it("says a lapsed music licence in Indonesian", () => {
    expect(holdReason("music_license_expired")).toBe("Lisensi musik sudah berakhir");
    expect(refusal("music_license_expired", "localTime").error).toContain("Lisensi musik");
  });
});
