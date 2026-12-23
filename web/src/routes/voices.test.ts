import { describe, expect, it } from "vitest";

import { voicesAction } from "./voices";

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
  it.each(["", "Suara Sekar", "Sekar!", "voices/21m00Tcm4TlvDq8ikWAM"])("refuses %j as an ElevenLabs voice ID and says where to find one", async (id) => {
    const result = await saveVersion(id);
    expect(result).toMatchObject({ field: "providerVoiceId" });
    expect(result).toHaveProperty("error", expect.stringMatching(/My Voices.*Copy voice ID/));
  });

  it("goes on to the audio file once the ID can be valid", async () => {
    expect(await saveVersion(" 21m00Tcm4TlvDq8ikWAM ")).toMatchObject({ field: "file" });
  });
});
