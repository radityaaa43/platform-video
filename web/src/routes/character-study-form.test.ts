import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/api/client";

import { generateStudies } from "./character-study-form";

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
      expect(await generateStudies(path, form("description", count))).toEqual({ error: "Pilih jumlah Study, 1 sampai 4.", field: "count" });
    }
  });

  it("refuses an unknown source, on the source field", async () => {
    expect(await generateStudies(path, form("selfie", "1"))).toEqual({ error: "Pilih sumber Study.", field: "source" });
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
    expect(await generateStudies(path, form("street", "1", { sceneId: "4", setting: "  " }))).toEqual({ error: "Isi setting untuk place atau street.", field: "setting" });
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
