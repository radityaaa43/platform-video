import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/api/client";
import { otherVariantChoices, selectTakeAction } from "@/routes/take-selection";

vi.mock("@/api/client", () => ({ api: { PUT: vi.fn() } }));
const put = vi.mocked(api.PUT);

function submit(fields: [string, string][], status = 200) {
  put.mockResolvedValue({ response: new Response(null, { status }) } as never);
  const form = new FormData();
  for (const [k, v] of fields) form.append(k, v);
  const request = new Request("http://studio.test/brands/3/shots/7/selected-take", { method: "PUT", body: form });
  return selectTakeAction({ params: { brandId: "3", shotId: "7" }, request, context: {} } as never);
}

describe("selectTakeAction", () => {
  beforeEach(() => put.mockReset());

  it("selects the Take in this page's Storyboard Version only", async () => {
    expect(await submit([["takeId", "11"], ["storyboardVersionId", "5"]])).toEqual({});
    expect(put).toHaveBeenCalledWith("/brands/{brandId}/shots/{shotId}/selected-take", {
      params: { path: { brandId: 3, shotId: 7 } },
      body: { takeId: 11, storyboardVersionIds: [5] },
    });
  });

  it("uses the Take in every other Variant ticked under Pakai juga di Variant lain", async () => {
    await submit([["takeId", "11"], ["storyboardVersionId", "8"], ["storyboardVersionId", "9"]]);
    expect(put.mock.calls[0]![1]).toMatchObject({ body: { takeId: 11, storyboardVersionIds: [8, 9] } });
  });

  it("says why a Take that did not pass QC is refused", async () => {
    expect(await submit([["takeId", "11"], ["storyboardVersionId", "5"]], 409)).toEqual({ error: "Hanya Take dengan QC lulus yang bisa dipilih." });
  });
});

describe("otherVariantChoices", () => {
  const others = [
    { shotId: 7, storyboardVersionId: 8, variantPosition: 2, version: 1 },
    { shotId: 7, storyboardVersionId: 9, variantPosition: 3, version: 2, selectedTakeId: 11 },
    { shotId: 4, storyboardVersionId: 8, variantPosition: 2, version: 1 },
  ];

  it("offers the other Variants' versions of the Take's Shot that do not use the Take yet", () => {
    expect(otherVariantChoices(others, { id: 11, shotId: 7 }).map((o) => o.storyboardVersionId)).toEqual([8]);
    expect(otherVariantChoices(others, { id: 12, shotId: 7 }).map((o) => o.storyboardVersionId)).toEqual([8, 9]);
  });
});
