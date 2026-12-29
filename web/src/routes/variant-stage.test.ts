import { describe, expect, it } from "vitest";

import { lockConditions, shotQC, variantStage, type PackageView } from "@/routes/variant-stage";

const shots = [{ id: 1, position: 1 }, { id: 2, position: 2 }];
type TakeExtra = { kind?: "image" | "video"; qc?: "PASS" | "FAIL"; selected?: boolean; qcFailed?: string[]; qcNotes?: string; qcHeld?: string[]; qcReasons?: Record<string, string> };
const take = (shotId: number, extra: TakeExtra = {}) => ({ id: shotId * 10, shotId, kind: "video" as const, source: "generated" as const, purgeState: "available" as const, createdAt: "2026-01-01T00:00:00Z", ...extra });
const production = (takes: ReturnType<typeof take>[], extra: { pending?: boolean; awaiting?: boolean; running?: number } = {}) => ({
  renderJobs: extra.running ? [{ id: 1, shotId: extra.running, variantId: 1, step: "keyframe" as const, status: "processing" as const, provider: "fake", currency: "USD", estimatedMicros: 0 }] : [],
  takes,
  pending: extra.pending ?? false,
  shots: extra.awaiting ? [{ shotId: 1, step: "action" as const, attempts: 3, limit: 3, awaitingExtension: true, regenerationMicros: 0 }] : [],
  canExtendLimit: true,
});
type FinalQC = { result: "PASS" | "FAIL"; aspects: Record<string, "PASS" | "FAIL">; notes?: string; reasons?: Record<string, string> };
const video = (versions: { packageable: boolean; qc?: FinalQC }[], extra: { assembling?: boolean; pending?: boolean } = {}) =>
  ({ versions: versions.map((v, i) => ({ id: i + 1, ...v })), assembling: extra.assembling ?? false, pending: extra.pending ?? false, canRetry: true, canFinish: true }) as never;
const base = { locked: true, staff: true, canManage: true, canManagePackages: true, shots, packages: [] as PackageView[] };
const states = (r: ReturnType<typeof variantStage>) => r.stages?.map((s) => s.state).join(",");

describe("variantStage", () => {
  it("a draft with unmet conditions asks the Editor to finish them, and a Viewer to wait", () => {
    const editor = variantStage({ ...base, locked: false, unmet: 2 });
    expect(editor.open).toBe("shot");
    expect(editor.next.title).toBe("Selesaikan 2 syarat penguncian");
    expect(editor.next.action).toEqual({ label: "Lihat syarat", target: "lock" });
    const viewer = variantStage({ ...base, locked: false, staff: false, canManage: false });
    expect(viewer.stages).toBeNull();
    expect(viewer.next.title).toBe("Menunggu Editor mengunci");
    expect(viewer.next.action).toBeUndefined();
  });

  it("a complete draft names the lock as the next step", () => {
    const r = variantStage({ ...base, locked: false, unmet: 0 });
    expect(r.next.action).toEqual({ label: "Kunci versi", target: "lock" });
  });

  it("a locked version without production data (Brand Approver, Client Viewer) has no strip", () => {
    const r = variantStage({ ...base, staff: false });
    expect(r.stages).toBeNull();
    expect(r.open).toBe("shot");
  });

  it("running production is the current stage and offers no action", () => {
    const r = variantStage({ ...base, production: production([], { pending: true }) });
    expect(states(r)).toBe("done,current,upcoming,upcoming,upcoming");
    expect(r.open).toBe("produksi");
    expect(r.next.action).toBeUndefined();
  });

  it("a stopped Shot sends the Editor back to Produksi", () => {
    const r = variantStage({ ...base, production: production([take(1)], { awaiting: true }) });
    expect(r.open).toBe("produksi");
    expect(r.next.action?.target).toBe("produksi");
  });

  it("finished production waits for QC, then for the Editor's selection", () => {
    const unreviewed = variantStage({ ...base, production: production([take(1), take(2)]) });
    expect(states(unreviewed)).toBe("done,done,current,upcoming,upcoming");
    expect(unreviewed.next.title).toBe("2 Take menunggu QC");
    expect(unreviewed.next.detail).toContain("QC Reviewer");
    expect(unreviewed.next.action).toBeUndefined();
    const passed = variantStage({ ...base, production: production([take(1, { qc: "PASS", selected: true }), take(2, { qc: "PASS" })]) });
    expect(passed.open).toBe("take");
    expect(passed.next.title).toBe("Pilih Selected Take untuk 1 Shot");
    expect(passed.next.action).toEqual({ label: "Pilih Take", target: "take" });
  });

  it("every Selected Take set waits for the Video Version, then for Final Video QC", () => {
    const selected = production([take(1, { qc: "PASS", selected: true }), take(2, { qc: "PASS", selected: true })]);
    const assembling = variantStage({ ...base, production: selected, video: video([], { assembling: true }) });
    expect(states(assembling)).toBe("done,done,done,current,upcoming");
    expect(assembling.next.title).toBe("Video sedang dirakit");
    const waiting = variantStage({ ...base, production: selected, video: { ...(video([]) as object), awaitingSpeech: [{ shotId: 2, position: 2, failed: true }] } as never });
    expect(waiting.next.title).toBe("Video menunggu suara");

    const review = variantStage({ ...base, production: selected, video: video([{ packageable: false }]) });
    expect(review.open).toBe("video");
    expect(review.next.title).toBe("Menunggu Final Video QC");
  });

  it("a failed Final Video QC says what failed, why and what the Editor does next", () => {
    const selected = production([take(1, { qc: "PASS", selected: true }), take(2, { qc: "PASS", selected: true })]);
    const failed = { packageable: false, qc: { result: "FAIL" as const, aspects: { audio: "PASS" as const, cta: "FAIL" as const }, notes: "Ajakan terpotong" } };
    const at = (v: never, canManage = true) => variantStage({ ...base, canManage, production: selected, video: v });

    const human = at(video([failed]));
    expect(human.open).toBe("video");
    expect(human.next).toEqual({
      title: "Final Video QC gagal",
      detail: "Aspek gagal: Ajakan bertindak. Catatan QC Reviewer: Ajakan terpotong. Pilih Selected Take lain agar video dirakit ulang, atau unggah External Finish di tab Video.",
      action: { label: "Pilih Take", target: "take" },
    });

    const automated = at(video([{ packageable: false, qc: { result: "FAIL", aspects: { audio: "FAIL" }, notes: "", reasons: { audio: "Suara pecah di detik ke-3." } } }]), false);
    expect(automated.next.detail).toBe("Audio: Suara pecah di detik ke-3. Editor perlu memperbaiki videonya.");
    expect(automated.next.action).toEqual({ label: "Lihat Video", target: "video" });

    // The failure is history once the Editor acts on it: a new version is assembled, then waits for its own review.
    expect(at(video([failed], { assembling: true })).next.title).toBe("Video sedang dirakit");
    expect(at(video([{ packageable: false }, failed])).next.title).toBe("Menunggu Final Video QC");
  });

  it("keyframes that only wait for QC name who is awaited and offer no regeneration", () => {
    const r = variantStage({ ...base, production: production([take(1, { kind: "image" }), take(1, { kind: "image" }), take(2, { kind: "image" })]) });
    expect(r.open).toBe("produksi");
    expect(r.next.title).toBe("3 gambar awal Shot menunggu QC");
    expect(r.next.detail).toContain("QC Reviewer");
    expect(r.next.detail).toContain("tidak perlu membuat ulang");
    expect(r.next.action).toBeUndefined();
    // While an automated decision is due, no person is awaited.
    const automated = variantStage({ ...base, production: production([take(1, { kind: "image" }), take(2, { kind: "image" })]), video: video([], { pending: true }) });
    expect(automated.next.detail).toContain("Automated QC sedang menilainya");
    expect(automated.next.detail).not.toContain("QC Reviewer");
    // One it could not verify waits for a person, whatever it still does for the others.
    const held = variantStage({ ...base, production: production([take(1, { kind: "image", qcHeld: ["identity"] }), take(2, { kind: "image" })]), video: video([], { pending: true }) });
    expect(held.next.detail).toContain("QC Reviewer");
  });

  it("a failed Shot is named while another still produces, but not while its own new attempt runs", () => {
    const takes = [take(1, { kind: "image", qc: "FAIL", qcFailed: ["anatomy"] })];
    expect(variantStage({ ...base, production: production(takes, { pending: true, running: 2 }) }).next.title).toBe("Gambar awal Shot 1 gagal QC");
    expect(variantStage({ ...base, production: production(takes, { pending: true, running: 1 }) }).next.title).toBe("Produksi sedang berjalan");
  });

  it("a keyframe that failed QC names the Shot, the aspect and the note, and leads to the regeneration", () => {
    const failed = production([take(1, { kind: "image" }), take(2, { kind: "image", qc: "FAIL", qcFailed: ["anatomy"], qcNotes: "Enam jari" })]);
    const r = variantStage({ ...base, production: failed });
    expect(r.next.title).toBe("Gambar awal Shot 2 gagal QC");
    expect(r.next.detail).toContain("Aspek gagal: Anatomi. Catatan QC Reviewer: Enam jari.");
    expect(r.next.action).toEqual({ label: "Buka Produksi", target: "produksi" });
    const reader = variantStage({ ...base, canManage: false, production: failed });
    expect(reader.next.detail).toContain("Editor perlu membuat ulang");
    expect(reader.next.action).toBeUndefined();
  });

  it("a failed keyframe beside one that still waits, or one that passed, asks for nothing yet", () => {
    const other = take(2);
    const waiting = variantStage({ ...base, production: production([other, take(1, { kind: "image", qc: "FAIL" }), take(1, { kind: "image" })]) });
    expect(waiting.next.title).toBe("1 gambar awal Shot menunggu QC");
    // The still passed but no video came of it: a job failed, which is not a QC matter.
    const stopped = variantStage({ ...base, production: production([other, take(1, { kind: "image", qc: "FAIL" }), take(1, { kind: "image", qc: "PASS" })]) });
    expect(stopped.next.title).toBe("Produksi perlu perhatian");
  });

  it("a video Take that failed QC shows Automated QC's reason and leads to the regeneration", () => {
    const r = variantStage({ ...base, production: production([take(1, { qc: "PASS", selected: true }), take(2, { qc: "FAIL", qcFailed: ["contact"], qcReasons: { contact: "Jari menembus botol." } })]) });
    expect(r.open).toBe("take");
    expect(r.next.title).toBe("Take Shot 2 gagal QC");
    expect(r.next.detail).toContain("Jari menembus botol.");
    expect(r.next.action).toEqual({ label: "Buka Produksi", target: "produksi" });
  });

  it("several failed Shots are counted, with the first one's reason", () => {
    const fail = { qc: "FAIL" as const, qcFailed: ["claims"], qcNotes: "Klaim salah" };
    const r = variantStage({ ...base, production: production([take(1, fail), take(2, fail)]) });
    expect(r.next.title).toBe("2 Shot gagal QC");
    expect(r.next.detail).toMatch(/^Shot 1: Aspek gagal: Klaim\./);
  });

  describe("after the packages exist", () => {
    const selected = production([take(1, { qc: "PASS", selected: true }), take(2, { qc: "PASS", selected: true })]);
    const at = (...packages: PackageView[]) => variantStage({ ...base, production: selected, video: video([{ packageable: true }]), packages });
    const submitted = (publicationStatus: PackageView["publicationStatus"], state: "pending" | "approved" | "not_required" = "approved"): PackageView => ({ status: "submitted", approval: { state, decisions: [] }, publicationStatus });
    const revision: PackageView = {
      status: "submitted",
      publicationStatus: "revision_requested",
      approval: { state: "revision_requested", decisions: [{ decision: "approved", comment: "Bagus" }, { decision: "revision_requested", comment: "Ganti caption" }] },
    };

    it("a Revision Request is the next step, with the Brand Approver's comment, before anything else", () => {
      const r = at({ status: "draft", publicationStatus: "draft" }, submitted("live"), revision);
      expect(states(r)).toBe("done,done,done,done,current");
      expect(r.next.title).toBe("Perlu revisi (1 dari 3 paket posting)");
      expect(r.next.detail).toContain("Ganti caption");
      expect(r.next.detail).not.toContain("Bagus");
      expect(r.next.action).toEqual({ label: "Buka Paket posting", target: "paket" });
    });

    it.each([
      ["Menunggu persetujuan", submitted("waiting_for_approval", "pending"), "current"],
      ["Disetujui", submitted("approved"), "done"],
      ["Siap dijadwalkan", submitted("approved", "not_required"), "done"],
      ["Terjadwal", submitted("scheduled"), "done"],
      ["Posting ditahan", submitted("on_hold"), "done"],
      ["Posting gagal dikirim", submitted("failed"), "done"],
      ["Siap diunggah manual", submitted("upload_ready"), "done"],
      ["Status posting belum pasti", submitted("uncertain"), "done"],
      ["Posting sedang dikirim", submitted("sending"), "done"],
      ["Tayang", submitted("live"), "done"],
    ])("a submitted package reads %s", (title, pack, paket) => {
      const r = at(pack);
      expect(r.next.title).toBe(title);
      expect(r.next.action).toEqual({ label: "Buka Publikasi", target: "publication" });
      expect(r.stages?.at(-1)?.state).toBe(paket);
    });

    it("a post with an unknown result says who may retry it and that a retry is safe", () => {
      expect(at(submitted("uncertain")).next.detail).toBe("Hasil kiriman belum diketahui. Account Manager atau Publisher bisa mencoba ulang di Publikasi. Coba ulang memeriksa channel lebih dulu, jadi tidak tayang dua kali.");
    });

    it("the package that needs someone most decides the step", () => {
      expect(at(submitted("live"), submitted("waiting_for_approval", "pending")).next.title).toBe("Menunggu persetujuan (1 dari 2 paket posting)");
      expect(at(submitted("waiting_for_approval", "pending"), submitted("on_hold")).next.title).toBe("Posting ditahan (1 dari 2 paket posting)");
      expect(at(submitted("approved"), submitted("on_hold"), submitted("uncertain")).next.title).toBe("Status posting belum pasti (1 dari 3 paket posting)");
    });
  });

  it("a passed video leads to its packages", () => {
    const selected = production([take(1, { qc: "PASS", selected: true }), take(2, { qc: "PASS", selected: true })]);
    const passed = video([{ packageable: true }]);
    const draft = variantStage({ ...base, production: selected, video: passed, packages: [{ status: "draft", publicationStatus: "draft" }, { status: "submitted", publicationStatus: "waiting_for_approval", approval: { state: "pending", decisions: [] } }] });
    expect(states(draft)).toBe("done,done,done,done,current");
    expect(draft.open).toBe("paket");
    expect(draft.next.title).toBe("Ajukan 1 paket posting");
  });
});

describe("shotQC", () => {
  it("judges a Shot by its video Takes once it has any, else by its keyframes", () => {
    const failedStill = take(1, { kind: "image", qc: "FAIL" });
    expect(shotQC([], 1)).toBe("none");
    expect(shotQC([failedStill], 1)).toBe("failed");
    expect(shotQC([failedStill, take(1)], 1)).toBe("waiting");
    expect(shotQC([take(1, { qc: "FAIL" }), take(1, { qc: "PASS" })], 1)).toBe("passed");
    expect(shotQC([take(2, { qc: "FAIL" })], 1)).toBe("none");
  });
});

describe("lockConditions", () => {
  it("lists the nine lock conditions and marks the ones without a gap as done", () => {
    const rows = lockConditions([
      { check: "timeline", message: "Total durasi 20 detik belum sama dengan target 30 detik." },
      { check: "shot_purpose", shotId: 4, message: "Shot 1, Hook: tujuan belum ditulis." },
      { check: "shot_purpose", shotId: 5, message: "Shot 2, Product reveal: tujuan belum ditulis." },
      { check: "voice", shotId: 4, message: "Shot 1, Hook: Voice Version Character ini belum punya ElevenLabs voice ID." },
    ]);
    expect(rows).toHaveLength(9);
    expect(rows.filter((r) => r.done)).toHaveLength(6);
    expect(rows.find((r) => r.check === "shot_purpose")?.gaps).toHaveLength(2);
    expect(rows.find((r) => r.check === "voice")).toMatchObject({ label: "Voice Version punya ElevenLabs voice ID", done: false });
  });
});
