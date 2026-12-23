import { afterEach, describe, expect, it, vi } from "vitest";

import { api } from "@/api/client";

import { voicesAction, voicesLoader } from "./voices";

async function saveVersion(providerVoiceId: string) {
  const form = new FormData();
  form.set("intent", "version");
  form.set("voiceId", "1");
  form.set("language", "id-ID");
  form.set("providerVoiceId", providerVoiceId);
  const request = new Request("http://studio.test/brands/1/voices", { method: "POST", body: form });
  return voicesAction({ params: { brandId: "1" }, request } as unknown as Parameters<typeof voicesAction>[0]);
}

describe("voicesAction", () => {
  it.each(["", "Suara Sekar", "Sekar", "Sekar!", "voices/21m00Tcm4TlvDq8ikWAM"])("refuses %j as an ElevenLabs voice ID and says what one looks like", async (id) => {
    expect(await saveVersion(id)).toMatchObject({ field: "providerVoiceId", error: expect.stringContaining("tanpa spasi, misalnya 21m00Tcm4TlvDq8ikWAM") });
  });

  it("goes on to the audio file once the ID can be valid", async () => {
    expect(await saveVersion(" 21m00Tcm4TlvDq8ikWAM ")).toMatchObject({ field: "file" });
  });
});

describe("the owner of the Voices", () => {
  it("is never the Agency when the address names a Brand that cannot exist", async () => {
    const post = vi.spyOn(api, "POST").mockResolvedValue(answer as never);
    await submit({ brandId: "abc" }, { intent: "create", name: "Suara Maya" });
    await submit({ brandId: "abc" }, version);
    expect(post).toHaveBeenNthCalledWith(1, "/brands/{brandId}/voices", expect.anything());
    expect(post).toHaveBeenNthCalledWith(2, "/brands/{brandId}/voices/{voiceId}/versions", expect.anything());
  });

  afterEach(() => vi.restoreAllMocks());

  const answer = { data: { voices: [] }, response: new Response() };
  const submit = (params: { brandId?: string }, fields: Record<string, string | File>) => {
    const form = new FormData();
    for (const [name, value] of Object.entries(fields)) form.set(name, value);
    return voicesAction({ params, request: new Request("http://studio.test/voices", { method: "POST", body: form }) } as unknown as Parameters<typeof voicesAction>[0]);
  };
  const version = { intent: "version", voiceId: "7", language: "id-ID", providerVoiceId: "21m00Tcm4TlvDq8ikWAM", file: new File(["RIFF"], "maya.wav", { type: "audio/wav" }) };

  it.each([
    ["the Agency on its own page", {}, "/agency/voices", "/agency/voices/{voiceId}/versions", { voiceId: 7 }],
    ["the Brand in the address", { brandId: "3" }, "/brands/{brandId}/voices", "/brands/{brandId}/voices/{voiceId}/versions", { brandId: 3, voiceId: 7 }],
  ])("is %s, for reading and for both saves", async (_, params, list, versions, path) => {
    const get = vi.spyOn(api, "GET").mockResolvedValue(answer as never);
    const post = vi.spyOn(api, "POST").mockResolvedValue(answer as never);
    await voicesLoader({ params } as unknown as Parameters<typeof voicesLoader>[0]);
    expect(get.mock.calls[0]?.[0]).toBe(list);
    expect(await submit(params, { intent: "create", name: "Suara Maya" })).toEqual({ ok: true });
    expect(post).toHaveBeenLastCalledWith(list, expect.objectContaining({ body: { name: "Suara Maya" } }));
    expect(await submit(params, version)).toEqual({ ok: true });
    expect(post).toHaveBeenLastCalledWith(versions, expect.objectContaining({ params: { path } }));
  });
});
