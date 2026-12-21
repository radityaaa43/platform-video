import { expect, type Page } from "@playwright/test";

/**
 * A Shot is animated only from a keyframe still that passed Take QC (#186). The QC Reviewer signed in on `page` passes
 * every still waiting in their queue, through the API, until `count` have passed: the critical aspects, without lip-sync,
 * which a still has none of.
 */
export async function passKeyframes(page: Page, count: number) {
  const { csrfToken } = (await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string };
  const aspects = Object.fromEntries(["identity", "anatomy", "contact", "sku_colour_logo", "claims", "rights"].map((a) => [a, "PASS"]));
  let passed = 0;
  await expect
    .poll(
      async () => {
        const { takes } = (await (await page.request.get("/api/v1/qc/takes")).json()) as { takes: { id: number; kind: string; brandId: number }[] };
        for (const t of takes.filter((t) => t.kind === "image")) {
          const res = await page.request.post(`/api/v1/brands/${t.brandId}/takes/${t.id}/review`, {
            headers: { "X-CSRF-Token": csrfToken, Origin: new URL(page.url()).origin },
            data: { aspects, notes: "" },
          });
          expect(res.status()).toBe(201);
          passed++;
        }
        return passed;
      },
      { timeout: 60_000 },
    )
    .toBeGreaterThanOrEqual(count);
}
