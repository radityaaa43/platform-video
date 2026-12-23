import { describe, expect, it, vi } from "vitest";

import { api } from "@/api/client";
import { claimsAction } from "./claims";
import { formatPeriod } from "./rights-format";
import { grantsAction } from "./usage-grants";

vi.mock("@/api/client", () => ({ api: { POST: vi.fn() } }));

function submit<T extends (args: never) => unknown>(action: T, fields: Record<string, string | string[]>): Promise<unknown> {
  const body = new FormData();
  for (const [name, value] of Object.entries(fields)) for (const v of [value].flat()) body.append(name, v);
  const request = new Request("http://localhost/brands/1/claims", { method: "POST", body });
  return Promise.resolve(action({ request, params: { brandId: "1" }, context: {} } as never));
}

const claim = { intent: "create", text: "Halal", sources: "Sertifikat MUI", scopeKind: "brand", validFrom: "2026-12-01T00:00", validUntil: "2027-12-01T00:00" };

// Every check below runs before the API call, so a mistake never leaves the browser.
describe("claimsAction", () => {
  it("asks for the claim text", async () => {
    expect(await submit(claimsAction, { ...claim, text: "  " })).toEqual({ error: "Isi teks klaim." });
  });

  it("asks for at least one source, one per line", async () => {
    expect(await submit(claimsAction, { ...claim, sources: " \n " })).toEqual({ error: "Isi sedikitnya satu sumber, satu per baris." });
  });

  it("asks for a Product or SKU when the scope is narrower than the Brand", async () => {
    const error = { error: "Pilih sedikitnya satu Product atau SKU untuk cakupan ini." };
    expect(await submit(claimsAction, { ...claim, scopeKind: "products" })).toEqual(error);
    expect(await submit(claimsAction, { ...claim, scopeKind: "skus", productId: ["3"] })).toEqual(error); // a leftover Product pick is not a SKU
  });

  it("refuses a period that is empty or ends before it starts", async () => {
    const error = { error: "Isi periode berlaku, dan pastikan tanggal berakhir setelah tanggal mulai." };
    expect(await submit(claimsAction, { ...claim, validFrom: "" })).toEqual(error);
    expect(await submit(claimsAction, { ...claim, validUntil: claim.validFrom })).toEqual(error);
  });
});

describe("grantsAction", () => {
  const grant = { intent: "create", assetKind: "voice", assetId: "7", scope: "Skincare", validFrom: "2026-12-01T00:00", validUntil: "2027-12-01T00:00" };

  it("asks for the Character or Voice by the kind chosen", async () => {
    expect(await submit(grantsAction, { ...grant, assetId: "" })).toEqual({ errors: { assetId: "Pilih satu Voice." } });
    expect(await submit(grantsAction, { ...grant, assetKind: "character", assetId: "" })).toEqual({ errors: { assetId: "Pilih satu Character." } });
  });

  it("answers every empty field at once, each beside its own field", async () => {
    expect(await submit(grantsAction, { ...grant, assetId: "", scope: " ", validFrom: "", validUntil: "" })).toEqual({
      errors: { assetId: "Pilih satu Voice.", scope: "Isi lingkup izin.", validFrom: "Isi tanggal mulai.", validUntil: "Isi tanggal berakhir." },
    });
  });

  it("refuses an end that is not after the start", async () => {
    expect(await submit(grantsAction, { ...grant, validUntil: grant.validFrom })).toEqual({ errors: { validUntil: "Pilih tanggal berakhir setelah tanggal mulai." } });
  });

  it("puts an asset the server refuses beside the asset field", async () => {
    vi.mocked(api.POST).mockResolvedValue({ error: { error: "invalid_input" }, response: new Response(null, { status: 400 }) } as never);
    expect(await submit(grantsAction, grant)).toEqual({ errors: { assetId: "Voice ini tidak bisa dipilih. Pilih yang lain." } });
  });
});

describe("validity period", () => {
  it("shows dates only, and says so when there is no end", () => {
    expect(formatPeriod("2026-12-01T12:00:00Z", "2027-12-01T12:00:00Z")).toBe("1 Des 2026 sampai 1 Des 2027");
    expect(formatPeriod("2026-12-01T12:00:00Z", null)).toBe("mulai 1 Des 2026, tanpa batas waktu");
  });
});
