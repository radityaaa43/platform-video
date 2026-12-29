import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/api/client";

import { characterAction, characterLoader } from "./character";
import { charactersAction, charactersLoader } from "./characters";

const brand = "/brands/{brandId}/characters";
const agency = "/agency/characters";
const version = "/{characterId}/versions/{version}";
const image = new File(["png"], "maya.png", { type: "image/png" });

const args = (params: Record<string, string>, fields: Record<string, string | File> = {}) => {
  const body = new FormData();
  for (const [name, value] of Object.entries(fields)) body.set(name, value);
  return { params, request: new Request("http://studio.test/", { method: "POST", body }) } as unknown as Parameters<typeof characterAction>[0];
};

describe("the owner of a Character", () => {
  const character = { id: 7, name: "Maya", versions: [{ version: 1 }] };
  const answer = () => ({ data: { characters: [character] }, response: new Response() }) as never;
  let get: ReturnType<typeof vi.spyOn>;
  let sent: ReturnType<typeof vi.spyOn>[];
  beforeEach(() => {
    get = vi.spyOn(api, "GET").mockImplementation(async () => answer());
    sent = [vi.spyOn(api, "POST").mockImplementation(async () => answer()), vi.spyOn(api, "PUT").mockImplementation(async () => answer())];
  });
  afterEach(() => vi.restoreAllMocks());

  const requests: [string, Record<string, string | File>][] = [
    ["", { intent: "identity", subject: "woman", pronouns: "she_her", physicalDescription: "" }],
    ["/studies", { intent: "studies", source: "cafe", count: "1" }],
    ["/studies", { intent: "voice-studies", source: "voice_description", count: "1" }],
    ["/studies/{studyId}/voice", { intent: "save-voice", studyId: "3", name: "Suara Maya" }],
    ["/studies/{studyId}/choose", { intent: "choose-study", studyId: "3" }],
    ["/images", { intent: "image", kind: "angle", file: image }],
    ["/checks/{check}", { intent: "check", check: "voice_version", voiceVersionId: "4" }],
    ["/checks/{check}", { intent: "check", check: "scene_test", sceneId: "5", setting: "kafe", file: image }],
    ["/lock", { intent: "lock" }],
  ];

  it.each([
    ["the Agency when the address names no Brand", {}, agency],
    ["the Brand in the address", { brandId: "3" }, brand],
    ["never the Agency when the address names a Brand that cannot exist", { brandId: "abc" }, brand],
  ])("is %s, for every request of the pages", async (_, params, library) => {
    await charactersLoader(args(params));
    expect(get).toHaveBeenLastCalledWith(library, ...(library === brand ? [expect.anything()] : []));
    expect(await charactersAction(args(params, { name: "Maya", file: image, realPerson: "no" }))).toEqual({ ok: true });
    expect(sent[0]).toHaveBeenLastCalledWith(library, expect.anything());

    await characterLoader(args({ ...params, characterId: "7" }));
    expect(get).toHaveBeenLastCalledWith(`${library}${version}/studies`, expect.anything());

    for (const spy of sent) spy.mockClear();
    for (const [, fields] of requests) expect(await characterAction(args({ ...params, characterId: "7" }, { version: "1", ...fields }))).toEqual({ ok: true });
    expect(sent.flatMap((spy) => spy.mock.calls.map((call: unknown[]) => call[0])).sort()).toEqual(requests.map(([path]) => `${library}${version}${path}`).sort());
  });

  it("asks the Agency for no Scenes, and refuses its Scene test without a setting", async () => {
    await characterLoader(args({ characterId: "7" }));
    expect(get.mock.calls.map((call: unknown[]) => call[0])).toEqual([agency, "/agency/voices", `${agency}${version}/studies`]);
    for (const setting of ["", "  ", "x".repeat(101)]) {
      expect(await characterAction(args({ characterId: "7" }, { version: "1", intent: "check", check: "scene_test", setting, file: image }))).toMatchObject({ field: "setting" });
    }
    expect(sent[0]).not.toHaveBeenCalled();
  });

  it("answers a Character of another owner like one that does not exist", async () => {
    await expect(characterLoader(args({ characterId: "8" }))).rejects.toMatchObject({ status: 404 });
  });
});

describe("adding a Character without a master portrait", () => {
  afterEach(() => vi.restoreAllMocks());

  it("sends the name and persona only", async () => {
    const post = vi.spyOn(api, "POST").mockResolvedValue({ data: {}, response: new Response() } as never);
    const empty = new File([], "");
    expect(await charactersAction(args({ brandId: "3" }, { name: "Maya", persona: "Ramah.", file: empty }))).toEqual({ ok: true });
    const [, init] = post.mock.calls[0] as unknown as [string, { bodySerializer: () => FormData }];
    expect([...init.bodySerializer().keys()]).toEqual(["name", "persona"]);
  });
});

describe("choosing a Study", () => {
  afterEach(() => vi.restoreAllMocks());

  it("asks for the skin-texture check only when that button was pressed", async () => {
    const post = vi.spyOn(api, "POST").mockImplementation(async () => ({ data: {}, response: new Response() }) as never);
    for (const [fields, query] of [
      [{}, undefined],
      [{ as: "skin_texture" }, { as: "skin_texture" }],
    ] as const) {
      await characterAction(args({ brandId: "3", characterId: "7" }, { version: "1", intent: "choose-study", studyId: "3", ...fields }));
      expect(post).toHaveBeenLastCalledWith(`${brand}${version}/studies/{studyId}/choose`, { params: { path: { brandId: 3, characterId: 7, version: 1, studyId: 3 }, query } });
    }
  });
});
