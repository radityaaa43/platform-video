import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/api/client";
import { forgetAll, forget, keep, recall } from "@/lib/unsaved-work";
import { signOutAction } from "@/routes/app-layout";

const stored = new Map<string, string>();
vi.stubGlobal("sessionStorage", {
  getItem: (k: string) => stored.get(k) ?? null,
  setItem: (k: string, v: string) => stored.set(k, v),
  removeItem: (k: string) => stored.delete(k),
  key: (i: number) => [...stored.keys()][i] ?? null,
  get length() {
    return stored.size;
  },
});

const sari = { email: "sari@agency.test", item: "package:7" };
const budi = { email: "budi@agency.test", item: "package:7" };

describe("a form's values kept over an ended session", () => {
  beforeEach(() => stored.clear());

  it("come back as they were typed, with the values the form opened with", () => {
    keep(sari, "caption=Lama", "caption=Baris+satu%0ABaris+dua+%26+100%25&claimId=3&claimId=5");
    const kept = recall(sari)!;
    expect(kept.opened).toBe("caption=Lama");
    expect(kept.values.get("caption")).toBe("Baris satu\nBaris dua & 100%");
    expect(kept.values.getAll("claimId")).toEqual(["3", "5"]);
  });

  it("belong to one person and one item", () => {
    keep(sari, "", "caption=Rahasia");
    expect(recall(budi)).toBeNull();
    expect(recall({ ...sari, item: "package:70" })).toBeNull();
  });

  it("are gone once forgotten", () => {
    keep(sari, "", "caption=Baru");
    forget(sari);
    expect(recall(sari)).toBeNull();
  });

  it("are gone, everyone's, when a person signs out, and nothing else of the tab is", async () => {
    keep(sari, "", "caption=Satu");
    keep(budi, "", "caption=Dua");
    stored.set("chunk-reload", "1");
    vi.spyOn(api, "DELETE").mockResolvedValue({ response: new Response(null, { status: 204 }) } as never);
    await signOutAction();
    expect([...stored.keys()]).toEqual(["chunk-reload"]);
  });

  it("stay when signing out failed and the session is still live", async () => {
    keep(sari, "", "caption=Satu");
    vi.spyOn(api, "DELETE").mockResolvedValue({ response: new Response(null, { status: 500 }) } as never);
    await expect(signOutAction()).rejects.toBeInstanceOf(Response);
    expect(recall(sari)).not.toBeNull();
  });

  it("are ignored when the browser blocks storage", () => {
    vi.spyOn(sessionStorage, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    expect(recall(sari)).toBeNull();
    forgetAll();
  });
});
