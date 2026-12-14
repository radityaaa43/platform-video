import { useRouteLoaderData } from "react-router";

import type { appLoader } from "@/routes/app-layout";

/** Client Viewer and Brand Approver only look: pages drop the production internals for them. A person with any working role is not read-only. */
export function isReadOnlyRole(roles: readonly string[]): boolean {
  return roles.length > 0 && roles.every((r) => r === "client_viewer" || r === "brand_approver");
}

/** Whether the signed-in person only reads on this Brand (Client Viewer and Brand Approver), so its pages drop the production internals. */
export function useIsReadOnly(brandId: number): boolean {
  return isReadOnlyRole(useBrandRoles(brandId));
}

/** The signed-in person's roles on one Brand, from the Brands they are assigned to; empty when they hold no assignment. */
export function useBrandRoles(brandId: number): readonly string[] {
  return useRouteLoaderData<typeof appLoader>("app")?.brands.find((b) => b.id === brandId)?.roles ?? [];
}
