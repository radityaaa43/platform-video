import { Outlet, redirect, useLoaderData, useMatches, useRouteLoaderData } from "react-router";

import { api, setCsrfToken } from "@/api/client";
import { AppShell } from "@/design-system/components/app-shell";
import { buildCrumbs } from "@/lib/crumbs";
import { roleLabel } from "@/messages";
import type { clientLoader } from "@/routes/client";

/** Every signed-in page loads the session first; without one the browser goes to the login page. */
export async function appLoader() {
  const { data, response } = await api.GET("/session");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  setCsrfToken(data.csrfToken);
  return data;
}

export async function signOutAction() {
  const { response } = await api.DELETE("/session");
  // 401: the session had already ended. Anything else leaves it live, so say so instead of pretending.
  if (!response.ok && response.status !== 401) throw new Response(null, { status: response.status });
  setCsrfToken("");
  return redirect("/login");
}

export function AppLayout() {
  const { user } = useLoaderData<typeof appLoader>();
  const matches = useMatches();
  const brand = (matches.find((m) => ["brand", "products", "scenes", "claims", "usage-grants", "characters", "character", "voices", "settings", "campaigns", "campaign"].includes(m.id))?.loaderData as { brand: { id: number; name: string } } | undefined)?.brand;
  const client = useRouteLoaderData<typeof clientLoader>("client");
  return (
    <AppShell
      user={{ email: user.email, agencyRole: user.agencyRole, roleLabel: user.agencyRole ? roleLabel[user.agencyRole] : undefined }}
      brand={brand ? { ...brand, clientName: client?.name } : undefined}
      crumbs={buildCrumbs(matches)}
    >
      <Outlet />
    </AppShell>
  );
}
