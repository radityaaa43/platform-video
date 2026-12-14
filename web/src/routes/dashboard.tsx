import { BellIcon, ClapperboardIcon, ClipboardCheckIcon, FilmIcon, LockIcon } from "lucide-react";
import { Link, redirect, useLoaderData, useRouteLoaderData } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { money } from "@/lib/money";
import type { appLoader } from "@/routes/app-layout";

type WorkItem = components["schemas"]["WorkItem"];

/** The Variant page a work item points at (the Storyboard route keeps the Variant in ?variant=). */
const variantPage = (i: WorkItem) => `/brands/${i.brandId}/campaigns/${i.campaignId}/storyboards/${i.adId}?variant=${i.variantId}`;

/** How each kind of work item reads and where it goes. Brand scoping and roles are the API's: this only words what it returns. */
function describe(i: WorkItem) {
  const where = i.campaignName ? `${i.brandName}, ${i.campaignName}` : i.brandName;
  switch (i.kind) {
    case "take_qc":
      return { icon: ClipboardCheckIcon, title: `${i.count}${i.more ? "+" : ""} Take menunggu QC`, meta: where, to: "/qc" };
    case "final_video_qc":
      return { icon: ClapperboardIcon, title: `${i.count}${i.more ? "+" : ""} Video Version menunggu Final Video QC`, meta: where, to: "/qc" };
    case "storyboard_draft":
      return { icon: LockIcon, title: `Kunci Storyboard Version Variant ${i.variantPosition}`, meta: where, to: variantPage(i) };
    case "shot_without_pass":
      return { icon: FilmIcon, title: `${i.count} Shot di Variant ${i.variantPosition} belum punya Take yang lulus`, meta: where, to: `${variantPage(i)}&tab=take` };
    case "notification":
      return { icon: BellIcon, title: `Batas generasi tercapai di Shot ${i.shotPosition}, Variant ${i.variantPosition}`, meta: where, to: `${variantPage(i)}#shot-${i.shotId}` };
  }
}

/** Agency staff get the cost box; anyone else (403) gets none, so a Brand Approver or Client Viewer never receives cost data. */
export async function dashboardLoader() {
  const { data, response } = await api.GET("/clients");
  if (response.status === 401) throw redirect("/login");
  return data ?? null;
}

/** Home for every role: the work that waits for this person, and for Agency staff the cost. */
export function DashboardPage() {
  // The Client list is for Agency staff; everyone else starts from their Brands.
  const staff = Boolean(useRouteLoaderData<typeof appLoader>("app")?.user.agencyRole);
  const costs = useLoaderData<typeof dashboardLoader>();
  const queue = useRouteLoaderData<typeof appLoader>("app")?.workQueue;
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Dashboard" />
      {queue?.length ? (
        <Section title="Perlu tindakan Anda">
          <DataList>
            {queue.map((i, n) => {
              const d = describe(i);
              return <DataListRow key={n} to={d.to} leading={<d.icon className="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />} title={d.title} meta={d.meta} />;
            })}
          </DataList>
        </Section>
      ) : null}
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
      {queue === null ? (
        <Alert variant="destructive">
          <AlertTitle>Antrean kerja belum bisa dimuat</AlertTitle>
          <AlertDescription>Muat ulang halaman. Pekerjaan Anda tetap ada.</AlertDescription>
        </Alert>
      ) : queue?.length ? null : (
        <EmptyState
          title="Semua beres"
          description="Tidak ada yang perlu Anda kerjakan sekarang. Pekerjaan yang menunggu Anda tampil di sini."
          action={
            <Button variant="outline" render={<Link to={staff ? "/clients" : "/brands"} />} className="max-md:h-11">
              {staff ? "Buka daftar Client" : "Buka Brand saya"}
            </Button>
          }
        />
      )}
    </div>
  );
}
