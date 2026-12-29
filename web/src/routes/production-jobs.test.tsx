import type { ComponentProps } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createMemoryRouter, RouterProvider } from "react-router";
import { describe, expect, it } from "vitest";

import { ProductionSection } from "./production-jobs";

type Props = ComponentProps<typeof ProductionSection>;

const shots = [{ id: 9, position: 3, role: "demonstration", productionRoute: "real_footage", audioMode: "voice_over" }] as Props["shots"];
const production = {
  pending: false,
  canExtendLimit: false,
  shots: [],
  renderJobs: [{ id: 1, shotId: 9, step: "voice", status: "succeeded", provider: "elevenlabs", estimatedMicros: 100, actualMicros: 100 }],
  takes: [{ id: 2, shotId: 9, renderJobId: 1, kind: "audio", qc: "PASS" }],
} as unknown as Props["production"];

describe("ProductionSection", () => {
  it("still waits for the clip of a Real Footage Shot that only has its speech", () => {
    const html = renderToStaticMarkup(
      <RouterProvider router={createMemoryRouter([{ path: "/", element: <ProductionSection production={production} shots={shots} versionId={1} canManage /> }])} />,
    );
    expect(html).toContain("Menunggu klip");
    expect(html).not.toContain("1 Take");
  });
});
