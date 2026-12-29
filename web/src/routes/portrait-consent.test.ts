import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/api/client";

import { characterAction } from "./character";
import { charactersAction } from "./characters";

vi.mock("@/api/client", () => ({ api: { POST: vi.fn() } }));
const post = vi.mocked(api.POST);

const png = new File(["x"], "nadia.png", { type: "image/png" });
const note = "Model release #7";
const params = { brandId: "1", characterId: "2", version: "1" };

async function send(action: typeof charactersAction | typeof characterAction, extra: Record<string, string>, file?: File) {
  const body = new FormData();
  for (const [k, v] of Object.entries(extra)) body.set(k, v);
  if (file) body.set("file", file);
  return action({ params, request: new Request("http://studio.test/", { method: "POST", body }) } as never);
}

/** The multipart text fields of the one upload. */
function sent() {
  const [, init] = post.mock.calls[0] as unknown as [string, { bodySerializer: () => FormData }];
  return Object.fromEntries([...init.bodySerializer()].filter(([, v]) => typeof v === "string"));
}

// The answer is checked before the API call, which checks it again.
describe.each([
  ["creating a Character", charactersAction, { name: "Nadia" }],
  ["replacing the master", characterAction, { intent: "image", kind: "master" }],
])("master portrait consent, %s", (_, action, base: Record<string, string>) => {
  beforeEach(() => {
    post.mockReset();
    post.mockResolvedValue({ response: new Response(null, { status: 201 }) } as never);
  });

  it("refuses a portrait without an answer, on the question", async () => {
    expect(await send(action, base, png)).toEqual({ error: "Pilih Ya atau Tidak.", field: "realPerson" });
    expect(post).not.toHaveBeenCalled();
  });

  it("refuses a real person without a note of at most 1000 characters, on the note", async () => {
    for (const licenseNote of ["", "   ", "x".repeat(1001)]) {
      expect(await send(action, { ...base, realPerson: "yes", licenseNote }, png)).toEqual({
        error: "Isi catatan lisensi atau persetujuan, paling banyak 1000 karakter.",
        field: "licenseNote",
      });
    }
    expect(post).not.toHaveBeenCalled();
  });

  it("sends the note of a real person, and only the answer otherwise", async () => {
    await send(action, { ...base, realPerson: "yes", licenseNote: ` ${note} ` }, png);
    expect(sent()).toMatchObject({ realPerson: "yes", licenseNote: note });
    post.mockClear();
    await send(action, { ...base, realPerson: "no", licenseNote: note }, png);
    expect(sent().realPerson).toBe("no");
    expect(sent()).not.toHaveProperty("licenseNote");
  });
});

describe("a Character without a portrait", () => {
  it("is not asked", async () => {
    post.mockReset();
    post.mockResolvedValue({ response: new Response(null, { status: 201 }) } as never);
    expect(await send(charactersAction, { name: "Nadia" })).toEqual({ ok: true });
    expect(sent()).toEqual({ name: "Nadia", persona: "" });
  });
});
