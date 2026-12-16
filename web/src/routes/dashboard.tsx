import { BellIcon, ClapperboardIcon, ClipboardCheckIcon, FilmIcon, LockIcon } from "lucide-react";
import { useState } from "react";
import { Link, redirect, useLoaderData, useRouteLoaderData } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Progress } from "@/design-system/ui/progress";
import { money } from "@/lib/money";
import { groupWork, type WorkGroup, type WorkItem } from "@/lib/work-groups";
import type { appLoader } from "@/routes/app-layout";
import { formatDeadline } from "@/routes/campaign-form";

/** Rows shown before "Lihat semua". */
const GROUP_LIMIT = 5;
/** Campaigns in the deadline strip. */
const DEADLINE_LIMIT = 4;

/** The Variant page a work item points at (the Storyboard route keeps the Variant in ?variant=). */
const variantPage = (i: WorkItem) => `/brands/${i.brandId}/campaigns/${i.campaignId}/storyboards/${i.adId}?variant=${i.variantId}`;

/** How each kind of work item reads when it is counted. Brand scoping and roles are the API's: this only words what it returns. */
const phrase = (i: WorkItem, n: number) => {
  const more = i.more ? "+" : "";
  switch (i.kind) {
    case "take_qc":
      return `${n}${more} Take menunggu QC`;
    case "final_video_qc":
      return `${n}${more} Video Version menunggu Final Video QC`;
    case "storyboard_draft":
      return `${n} Storyboard Version menunggu dikunci`;
    case "shot_without_pass":
      return `${n} Shot belum punya Take yang lulus`;
    case "notification":
      return `${n} batas generasi tercapai`;
  }
};

/** One row: a Campaign with what waits in it, or the QC item of a Brand. A lone item links to its own page, a Campaign with several to the Campaign. */
function describe(g: WorkGroup) {
  const { first } = g;
  const sums = new Map<WorkItem["kind"], { item: WorkItem; count: number }>();
  for (const i of g.items) sums.set(i.kind, { item: i, count: (sums.get(i.kind)?.count ?? 0) + i.count });
  const text = [...sums.values()].map((s) => phrase(s.item, s.count)).join(", ");
  if (!g.campaignId) return { icon: first.kind === "take_qc" ? ClipboardCheckIcon : ClapperboardIcon, title: text, meta: g.brandName, to: "/qc" };
  const icon = { storyboard_draft: LockIcon, shot_without_pass: FilmIcon, notification: BellIcon }[first.kind as "storyboard_draft"] ?? LockIcon;
  const to =
    g.items.length > 1
      ? `/brands/${g.brandId}/campaigns/${g.campaignId}`
      : first.kind === "shot_without_pass"
        ? `${variantPage(first)}&tab=take`
        : first.kind === "notification"
          ? `${variantPage(first)}#shot-${first.shotId}`
          : variantPage(first);
  return { icon, title: g.campaignName, meta: `${g.brandName}, ${text}`, to };
}

/** Agency Admin only gets the cost box; anyone else gets none, so no other role ever receives cost data. */
export async function dashboardLoader() {
  const { data: session, response } = await api.GET("/session");
  if (response.status === 401) throw redirect("/login");
  const [clients, brands] = await Promise.all([session?.user.agencyRole === "agency_admin" ? api.GET("/clients") : null, api.GET("/brands")]);
  // The Campaigns of the Brands the person is assigned to; the ones that still owe Deliverables, nearest deadline first.
  const lists = await Promise.all(
    (brands.data?.brands ?? []).map(async (b) => {
      const { data } = await api.GET("/brands/{brandId}/campaigns", { params: { path: { brandId: b.id } } });
      return (data?.campaigns ?? []).map((c) => ({ ...c, brandId: b.id, brandName: b.name }));
    }),
  );
  const deadlines = lists
    .flat()
    .filter((c) => c.deliverablesDelivered < c.deliverableTarget)
    .sort((a, b) => a.deadline.localeCompare(b.deadline))
    .slice(0, DEADLINE_LIMIT);
  return { costs: clients?.data ?? null, deadlines };
}

/** Home for every role: the work that waits for this person, the nearest Campaign deadlines, and for the Agency Admin the cost. */
export function DashboardPage() {
  // The Client list is for Agency staff; everyone else starts from their Brands.
  const staff = Boolean(useRouteLoaderData<typeof appLoader>("app")?.user.agencyRole);
  const { costs, deadlines } = useLoaderData<typeof dashboardLoader>();
  const app = useRouteLoaderData<typeof appLoader>("app");
  const queue = app?.workQueue;
  const [all, setAll] = useState(false);
  const groups = queue ? groupWork(queue, Boolean(app?.brands.some((b) => b.roles.includes("qc_reviewer")))) : [];
  const shown = all ? groups : groups.slice(0, GROUP_LIMIT);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Dashboard" />
      {groups.length ? (
        <Section
          title="Perlu tindakan Anda"
          action={
            groups.length > GROUP_LIMIT ? (
              <Button variant="ghost" size="sm" aria-expanded={all} onClick={() => setAll(!all)}>
                {all ? "Tampilkan lebih sedikit" : `Lihat semua (${groups.length})`}
              </Button>
            ) : undefined
          }
        >
          <DataList>
            {shown.map((g) => {
              const d = describe(g);
              return (
                <DataListRow
                  key={g.key}
                  to={d.to}
                  leading={<d.icon className="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />}
                  title={d.title}
                  meta={d.meta}
                  trailing={g.total > 1 ? `${g.total} hal` : undefined}
                />
              );
            })}
          </DataList>
        </Section>
      ) : null}
      {deadlines.length ? (
        <Section title="Tenggat Campaign">
          <DataList>
            {deadlines.map((c) => (
              <DataListRow
                key={c.id}
                to={`/brands/${c.brandId}/campaigns/${c.id}`}
                title={c.name}
                meta={`${c.brandName}, tenggat ${formatDeadline(c.deadline)}, ${c.deliverablesDelivered} dari ${c.deliverableTarget} Deliverable`}
                trailing={<Progress value={Math.round((c.deliverablesDelivered / c.deliverableTarget) * 100)} aria-label={`Deliverable ${c.name}`} className="w-24" />}
              />
            ))}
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
      ) : groups.length ? null : (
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
