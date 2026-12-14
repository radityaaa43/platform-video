import { Link, redirect, useLoaderData, useRouteLoaderData } from "react-router";

import { api } from "@/api/client";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { Button } from "@/design-system/ui/button";
import { money } from "@/lib/money";
import type { appLoader } from "@/routes/app-layout";

/** Agency staff get the cost box; anyone else (403) gets none, so a Brand Approver or Client Viewer never receives cost data. */
export async function dashboardLoader() {
  const { data, response } = await api.GET("/clients");
  if (response.status === 401) throw redirect("/login");
  return data ?? null;
}

/** Placeholder home: shows no figures until there is production data to count. */
export function DashboardPage() {
  // The Client list is for Agency staff; everyone else starts from their Brands.
  const staff = Boolean(useRouteLoaderData<typeof appLoader>("app")?.user.agencyRole);
  const costs = useLoaderData<typeof dashboardLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Dashboard" />
      {costs ? (
        <Section title="Biaya">
          <p className="max-w-[70ch] text-pretty text-muted-foreground">
            Biaya hanya informasi dan tidak pernah menghentikan produksi. Total per Client, Brand, Campaign, dan Variant ada di halamannya masing-masing.
          </p>
          <StatGrid>
            <StatTile label="Total biaya" value={money(costs.total.actualMicros)} hint={`Perkiraan ${money(costs.total.estimatedMicros)}`} />
          </StatGrid>
          {costs.agencyOverhead ? (
            <p className="text-meta text-muted-foreground">Overhead Agency {money(costs.agencyOverhead.actualMicros)}, di luar total ini. Hanya Agency Admin yang melihatnya.</p>
          ) : null}
        </Section>
      ) : null}
      <EmptyState
        title="Belum ada aktivitas"
        description="Antrean kerja dan ringkasan produksi tampil di sini setelah ada Campaign."
        action={
          <Button variant="outline" render={<Link to={staff ? "/clients" : "/brands"} />} className="max-md:h-11">
            {staff ? "Buka daftar Client" : "Buka Brand saya"}
          </Button>
        }
      />
    </div>
  );
}
