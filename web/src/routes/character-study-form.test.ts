import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/api/client";

import { estimateText, extractTraits, generateStudies, generateVoiceStudies, samplePreviews, saveStudyVoice, studyDetails, voiceDesignEstimate } from "./character-study-form";

vi.mock("@/api/client", () => ({ api: { POST: vi.fn() } }));
const post = vi.mocked(api.POST);

const path = { brandId: 1, characterId: 2, version: 1 };

function form(source: string, count: string, extra: Record<string, string> = {}) {
  const f = new FormData();
  f.set("source", source);
  f.set("count", count);
  for (const [k, v] of Object.entries(extra)) f.set(k, v);
  return f;
}

// The choices are checked before the API call, so a mistake never leaves the browser (the server checks again).
describe("generateStudies", () => {
  beforeEach(() => {
    post.mockReset();
    post.mockResolvedValue({ response: new Response(null, { status: 201 }) } as never);
  });

  it("refuses a count outside 1 to 4, on the count field", async () => {
    for (const count of ["0", "5", "2.5", ""]) {
      expect(await generateStudies(path, form("description", count))).toEqual({ error: "Pilih jumlahnya, 1 sampai 4.", field: "count" });
    }
  });

  it("refuses a lip-sync Study without a Voice Version, on the Voice Version field", async () => {
    expect(await generateStudies(path, form("lip_sync", "1"))).toEqual({ error: "Pilih Voice Version yang punya ID suara ElevenLabs.", field: "voiceVersionId" });
  });

  it("refuses an unknown source, on the source field", async () => {
    expect(await generateStudies(path, form("selfie", "1"))).toEqual({ error: "Pilih sumbernya.", field: "source" });
  });

  it("sends a reference angle or cross-scene test from the master portrait, without a Scene", async () => {
    expect(await generateStudies(path, form("side_profile", "2", { sceneId: "4", setting: "podcast" }))).toEqual({ ok: true });
    expect(await generateStudies(path, form("beach", "1"))).toEqual({ ok: true });
    expect(post.mock.calls.map((c) => (c[1] as { body: unknown }).body)).toEqual([
      { source: "side_profile", count: 2 },
      { source: "beach", count: 1 },
    ]);
  });

  it("asks a Scene placement for its Scene, and place and street for their setting", async () => {
    expect(await generateStudies(path, form("recreate", "1"))).toEqual({ error: "Pilih Scene.", field: "sceneId" });
    expect(await generateStudies(path, form("street", "1", { sceneId: "4", setting: "  " }))).toEqual({ error: "Isi latar untuk Place atau Street.", field: "setting" });
    expect(post).not.toHaveBeenCalled();
  });

  it("sends a placement with its Scene as image 2, and the setting only where the template takes one", async () => {
    await generateStudies(path, form("place", "3", { sceneId: "4", setting: " podcast " }));
    await generateStudies(path, form("recreate", "1", { sceneId: "5", setting: "ignored" }));
    expect(post.mock.calls.map((c) => (c[1] as { body: unknown }).body)).toEqual([
      { source: "place", count: 3, sceneId: 4, setting: "podcast" },
      { source: "recreate", count: 1, sceneId: 5 },
    ]);
  });
});

function design(fields: Record<string, string>) {
  const f = new FormData();
  for (const [k, v] of Object.entries({ source: "voice_design", count: "1", studyId: "7", language: "id", previewText: samplePreviews.id!, ...fields })) f.set(k, v);
  return f;
}

// A voice design names its voice description, a language and a preview text of 100 to 1000 characters.
describe("generateVoiceStudies", () => {
  it("refuses a preview text outside 100 to 1000 characters, saying how long it is", async () => {
    expect(await generateVoiceStudies(path, design({ previewText: "Halo." }))).toEqual({
      error: "Teks preview harus 100 sampai 1000 karakter; sekarang 5.",
      field: "previewText",
    });
    expect(await generateVoiceStudies(path, design({ previewText: "a".repeat(1001) }))).toMatchObject({ field: "previewText" });
  });

  it("refuses a design without its voice description or language", async () => {
    expect(await generateVoiceStudies(path, design({ studyId: "" }))).toEqual({ error: "Pilih deskripsi suara.", field: "studyId" });
    expect(await generateVoiceStudies(path, design({ language: "fr" }))).toEqual({ error: "Pilih bahasa preview.", field: "language" });
  });

  it("refuses a source that is not a voice Study", async () => {
    expect(await generateVoiceStudies(path, design({ source: "option4" }))).toEqual({ error: "Pilih sumbernya.", field: "source" });
  });

  it("offers sample preview texts the API accepts", () => {
    for (const text of Object.values(samplePreviews)) expect([...text].length).toBeGreaterThanOrEqual(100);
  });
});

describe("saveStudyVoice", () => {
  it("asks for the Voice name", async () => {
    const f = new FormData();
    f.set("studyId", "3");
    f.set("name", "  ");
    expect(await saveStudyVoice(path, f)).toEqual({ error: "Isi nama Voice.", field: "name" });
  });
});

describe("Study estimates and details", () => {
  it("states what one and four attempts cost", () => {
    expect(estimateText(40_000, "preview")).toBe("Perkiraan biaya US$0,04 per preview, US$0,16 untuk 4 preview.");
  });

  it("prices a voice design by its trimmed preview text, rounding up like the Estimator", () => {
    expect(voiceDesignEstimate(80_000, ` ${"a".repeat(100)} `)).toBe(8_000);
    expect(voiceDesignEstimate(80_001, "a".repeat(101))).toBe(8_081);
    expect(voiceDesignEstimate(80_000, "😀".repeat(100))).toBe(8_000);
  });

  it("lists only what the record holds, so a Study without them shows nothing", () => {
    expect(studyDetails({ prompt: "Halo", model: "m", settings: "" })).toEqual([
      { label: "Prompt", value: "Halo" },
      { label: "Model", value: "m" },
    ]);
    expect(studyDetails({ prompt: "", model: "", settings: "" })).toEqual([]);
  });
});

describe("extractTraits", () => {
  beforeEach(() => {
    post.mockReset();
    post.mockResolvedValue({ response: new Response(null, { status: 201 }) } as never);
  });

  function upload(licenseNote: string, file?: File) {
    const f = new FormData();
    f.set("licenseNote", licenseNote);
    if (file) f.set("file", file);
    return f;
  }
  const photo = new File(["x"], "ref.png", { type: "image/png" });

  it("refuses a missing or blank licence note, on its field, without an upload", async () => {
    for (const note of ["", "   "]) {
      expect(await extractTraits(path, upload(note, photo))).toEqual({ error: "Isi catatan lisensi atau persetujuan, paling banyak 1000 karakter.", field: "licenseNote" });
    }
    expect(post).not.toHaveBeenCalled();
  });

  it("refuses a missing photo, on the file field", async () => {
    expect(await extractTraits(path, upload("Stok #1"))).toEqual({ error: "Pilih gambar terlebih dahulu.", field: "file" });
    expect(post).not.toHaveBeenCalled();
  });

  it("uploads the note, then the photo", async () => {
    expect(await extractTraits(path, upload("  Stok #1  ", photo))).toEqual({ ok: true });
    const [url, init] = post.mock.calls[0]! as unknown as [string, { bodySerializer: () => FormData }];
    expect(url).toBe("/brands/{brandId}/characters/{characterId}/versions/{version}/studies/traits");
    const body = [...init.bodySerializer()];
    expect(body.map(([name]) => name)).toEqual(["licenseNote", "file"]);
    expect(body[0]![1]).toBe("Stok #1");
  });
});
