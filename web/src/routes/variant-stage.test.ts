import { describe, expect, it } from "vitest";

import { lockConditions, variantStage } from "@/routes/variant-stage";

const shots = [{ id: 1 }, { id: 2 }];
const take = (shotId: number, extra: { qc?: "PASS" | "FAIL"; selected?: boolean } = {}) => ({ id: shotId * 10, shotId, kind: "video" as const, source: "generated" as const, purgeState: "available" as const, createdAt: "2026-01-01T00:00:00Z", ...extra });
const production = (takes: ReturnType<typeof take>[], extra: { pending?: boolean; awaiting?: boolean } = {}) => ({
  renderJobs: [],
  takes,
  pending: extra.pending ?? false,
  shots: extra.awaiting ? [{ shotId: 1, step: "action" as const, attempts: 3, limit: 3, awaitingExtension: true, regenerationMicros: 0 }] : [],
  canExtendLimit: true,
});
const video = (versions: { packageable: boolean }[], extra: { assembling?: boolean } = {}) =>
  ({ versions: versions.map((v, i) => ({ id: i + 1, ...v })), assembling: extra.assembling ?? false, pending: false, canRetry: true, canFinish: true }) as never;
const base = { locked: true, staff: true, canManage: true, canManagePackages: true, shots, packages: [] as { status: "draft" | "submitted" }[] };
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
    expect(unreviewed.next.title).toBe("Take menunggu QC");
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
    const review = variantStage({ ...base, production: selected, video: video([{ packageable: false }]) });
    expect(review.open).toBe("video");
    expect(review.next.title).toBe("Menunggu Final Video QC");
  });

  it("a passed video leads to its packages, and submitted packages finish the journey", () => {
    const selected = production([take(1, { qc: "PASS", selected: true }), take(2, { qc: "PASS", selected: true })]);
    const passed = video([{ packageable: true }]);
    const draft = variantStage({ ...base, production: selected, video: passed, packages: [{ status: "draft" }, { status: "submitted" }] });
    expect(states(draft)).toBe("done,done,done,done,current");
    expect(draft.open).toBe("paket");
    expect(draft.next.title).toBe("Ajukan 1 Publication Package");
    const done = variantStage({ ...base, production: selected, video: passed, packages: [{ status: "submitted" }] });
    expect(states(done)).toBe("done,done,done,done,done");
    expect(done.next.action).toEqual({ label: "Buka Publikasi", target: "publication" });
  });
});

describe("lockConditions", () => {
  it("lists the seven lock conditions and marks the ones without a gap as done", () => {
    const rows = lockConditions([
      { check: "timeline", message: "Total durasi 20 detik belum sama dengan target 30 detik." },
      { check: "shot_purpose", shotId: 4, message: "Shot 1, Hook: tujuan belum ditulis." },
      { check: "shot_purpose", shotId: 5, message: "Shot 2, Product reveal: tujuan belum ditulis." },
      { check: "voice", shotId: 4, message: "Shot 1, Hook: Voice Version Character ini belum punya ElevenLabs voice ID." },
    ]);
    expect(rows).toHaveLength(7);
    expect(rows.filter((r) => r.done)).toHaveLength(4);
    expect(rows.find((r) => r.check === "shot_purpose")?.gaps).toHaveLength(2);
    expect(rows.find((r) => r.check === "voice")).toMatchObject({ label: "Voice Version punya ElevenLabs voice ID", done: false });
  });
});
