import { BellIcon, ClapperboardIcon, ClipboardCheckIcon, FilmIcon, LockIcon, Trash2Icon } from "lucide-react";
import { useState } from "react";
import { Link, redirect, useLoaderData, useRouteLoaderData, useSearchParams, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { Progress } from "@/design-system/ui/progress";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { Switch } from "@/design-system/ui/switch";
import { dashboardQuery, dashboardSearch } from "@/lib/dashboard-filter";
import { money } from "@/lib/money";
import { groupWork, type WorkGroup, type WorkItem } from "@/lib/work-groups";
import type { appLoader } from "@/routes/app-layout";
import { formatDeadline } from "@/routes/campaign-form";
import { channelLabel } from "@/routes/publication-form";

/** Rows shown before "Lihat semua". */
const GROUP_LIMIT = 5;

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
    case "purge_overdue":
      return `${n} Video Version melewati Purge Deadline, belum di-Purge`;
  }
};

/** One row: a Campaign with what waits in it, or the QC item of a Brand. A lone item links to its own page, a Campaign with several to the Campaign. */
function describe(g: WorkGroup) {
  const { first } = g;
  const sums = new Map<WorkItem["kind"], { item: WorkItem; count: number }>();
  for (const i of g.items) sums.set(i.kind, { item: i, count: (sums.get(i.kind)?.count ?? 0) + i.count });
  const text = [...sums.values()].map((s) => phrase(s.item, s.count)).join(", ");
  if (!g.campaignId) return { icon: first.kind === "take_qc" ? ClipboardCheckIcon : ClapperboardIcon, title: text, meta: g.brandName, to: "/qc" };
  const icon = { storyboard_draft: LockIcon, shot_without_pass: FilmIcon, notification: BellIcon, purge_overdue: Trash2Icon }[first.kind as "storyboard_draft"] ?? LockIcon;
  const to =
    g.items.length > 1
      ? `/brands/${g.brandId}/campaigns/${g.campaignId}`
      : first.kind === "shot_without_pass"
        ? `${variantPage(first)}&tab=take`
        : first.kind === "notification"
          ? `${variantPage(first)}#shot-${first.shotId}`
          : first.kind === "purge_overdue"
            ? `${variantPage(first)}&tab=video`
            : variantPage(first);
  return { icon, title: g.campaignName, meta: `${g.brandName}, ${text}`, to };
}

/** The cost box is the Agency Admin's: the page asks for cost only for that role. The API still decides what each role may read. */
export async function dashboardLoader({ request }: LoaderFunctionArgs) {
  const { data: session, response } = await api.GET("/session");
  if (response.status === 401) throw redirect("/login");
  // The URL holds the Campaign filters; the one endpoint answers the rows and both totals for them.
  const query = dashboardQuery(new URL(request.url).searchParams);
  const [clients, brands, board] = await Promise.all([
    session?.user.agencyRole === "agency_admin" ? api.GET("/clients") : null,
    api.GET("/brands"),
    api.GET("/dashboard/campaigns", { params: { query } }),
  ]);
  // Packages waiting for this person's decision, on the Brands where they are a Brand Approver: each links straight to its page.
  const approvals = (
    await Promise.all(
      (brands.data?.brands ?? [])
        .filter((b) => b.roles.includes("brand_approver"))
        .map(async (b) => {
          const { data } = await api.GET("/brands/{brandId}/publication-packages", { params: { path: { brandId: b.id } } });
          return (data?.packages ?? []).filter((p) => p.approval?.canDecide && p.approval.state === "pending").map((p) => ({ ...p, brandId: b.id, brandName: b.name }));
        }),
    )
  ).flat();
  return { costs: clients?.data ?? null, board: board.data ?? null, brands: brands.data?.brands ?? [], query, approvals };
}

type Board = NonNullable<Awaited<ReturnType<typeof dashboardLoader>>["board"]>;
type MyBrand = Awaited<ReturnType<typeof dashboardLoader>>["brands"][number];

/** A filter that picks one of `items`, or null for all of them; the choice lives in the URL under `param`. */
function FilterSelect({ id, label, param, items, onChange }: { id: string; label: string; param: string; items: { label: string; value: string | null }[]; onChange: (value: string | null) => void }) {
  const [params] = useSearchParams();
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Select items={items} value={params.get(param)} onValueChange={onChange}>
        <SelectTrigger id={id} className="w-full max-md:h-11">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>
            {items.map((item) => (
              <SelectItem key={item.value ?? "all"} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
    </Field>
  );
}

/** The Campaigns of the person's Brands, filtered; the totals count exactly the rows shown and each opens the records it counts. */
function CampaignSection({ board, brands, query }: { board: Board | null; brands: MyBrand[]; query: ReturnType<typeof dashboardQuery> }) {
  const [params, setParams] = useSearchParams();
  const set = (changes: Record<string, string | null>) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(changes)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    setParams(next);
  };
  const clients = [...new Map(brands.map((b) => [b.clientId, b.clientName])).entries()];
  const clientBrands = brands.filter((b) => !query.clientId || b.clientId === query.clientId);
  const filtered = Object.keys(query).length > 0;
  const search = dashboardSearch(query);
  return (
    <Section
      title="Campaign"
      action={
        filtered ? (
          <Button variant="ghost" size="sm" render={<Link to="/dashboard" />}>
            Atur ulang filter
          </Button>
        ) : undefined
      }
    >
      <div role="group" aria-label="Filter Campaign" className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <FilterSelect
          id="dashboard-client"
          label="Client"
          param="clientId"
          items={[{ label: "Semua Client", value: null }, ...clients.map(([id, name]) => ({ label: name, value: String(id) }))]}
          onChange={(v) => set({ clientId: v, brandId: null })}
        />
        <FilterSelect
          id="dashboard-brand"
          label="Brand"
          param="brandId"
          items={[{ label: "Semua Brand", value: null }, ...clientBrands.map((b) => ({ label: b.name, value: String(b.id) }))]}
          onChange={(v) => set({ brandId: v })}
        />
        {board?.owners.length ? (
          <FilterSelect
            id="dashboard-owner"
            label="Pemilik Campaign"
            param="ownerId"
            items={[{ label: "Semua pemilik", value: null }, ...board.owners.map((o) => ({ label: o.email, value: String(o.id) }))]}
            onChange={(v) => set({ ownerId: v })}
          />
        ) : null}
        <Field>
          <FieldLabel htmlFor="dashboard-deadline">Tenggat sampai</FieldLabel>
          <Input id="dashboard-deadline" type="date" className="max-md:h-11" value={query.deadline ?? ""} onChange={(e) => set({ deadline: e.target.value })} />
        </Field>
        <Field orientation="horizontal" className="sm:col-span-2 lg:col-span-4">
          <Switch id="dashboard-held" checked={query.held === "true"} onCheckedChange={(on) => set({ held: on ? "true" : null })} />
          <FieldContent>
            <FieldLabel htmlFor="dashboard-held" className="font-normal">
              Hanya Campaign dengan materi tertahan
            </FieldLabel>
            <FieldDescription>Publication Hold atau Takedown Task yang masih terbuka.</FieldDescription>
          </FieldContent>
        </Field>
      </div>
      {board ? (
        <>
          <StatGrid>
            <StatTile label="Campaign" value={board.campaigns.length} />
            <StatTile
              label="Deliverable disetujui"
              value={board.totals.approvedDeliverables}
              hint="Satu per Variant, berapa pun paket dan channel-nya"
              to={`/dashboard/deliverables${search}`}
            />
            <StatTile label="Post terbit" value={board.totals.publishedPosts} hint="Dihitung terpisah dari Deliverable" to={`/dashboard/posts${search}`} />
          </StatGrid>
          {board.campaigns.length ? (
            <DataList>
              {board.campaigns.map((c) => (
                <DataListRow
                  key={c.id}
                  to={`/brands/${c.brandId}/campaigns/${c.id}`}
                  title={c.name}
                  meta={`${c.clientName}, ${c.brandName}, tenggat ${formatDeadline(c.deadline)}, ${c.deliverablesDelivered} dari ${c.deliverableTarget} Deliverable`}
                  trailing={
                    <>
                      {c.held ? <Badge variant="warning">Materi tertahan</Badge> : null}
                      <Progress value={Math.min(100, Math.round((c.deliverablesDelivered / c.deliverableTarget) * 100))} aria-label={`Deliverable ${c.name}`} className="w-24" />
                    </>
                  }
                />
              ))}
            </DataList>
          ) : (
            <EmptyState
              title={filtered ? "Tidak ada Campaign yang cocok" : "Belum ada Campaign"}
              description={filtered ? "Ubah filter atau atur ulang untuk melihat semua Campaign Brand Anda." : "Campaign dari Brand Anda tampil di sini."}
            />
          )}
        </>
      ) : (
        <Alert variant="destructive">
          <AlertTitle>Campaign belum bisa dimuat</AlertTitle>
          <AlertDescription>Muat ulang halaman. Data Anda tetap ada.</AlertDescription>
        </Alert>
      )}
    </Section>
  );
}

/** Home for every role: the work that waits for this person, the filtered Campaigns with their Deliverable and Post counts, and for the Agency Admin the cost. */
export function DashboardPage() {
  // The Client list is for Agency staff; everyone else starts from their Brands.
  const app = useRouteLoaderData<typeof appLoader>("app");
  const staff = Boolean(app?.user.agencyRole);
  const { costs, board, brands, query, approvals } = useLoaderData<typeof dashboardLoader>();
  const queue = app?.workQueue;
  const [all, setAll] = useState(false);
  const groups = queue ? groupWork(queue, Boolean(app?.brands.some((b) => b.roles.includes("qc_reviewer")))) : [];
  // Packages waiting for a decision come first: for a Brand Approver they are the whole job.
  const rows = [
    ...approvals.map((p) => ({
      key: `package-${p.id}`,
      icon: ClipboardCheckIcon,
      title: p.variant.coreMessage,
      meta: `${p.brandName}, ${p.variant.campaignName}, ${channelLabel[p.account.channel]} @${p.account.handle}, menunggu keputusan Anda`,
      to: `/brands/${p.brandId}/approvals/${p.id}`,
      trailing: undefined as string | undefined,
    })),
    ...groups.map((g) => ({ key: g.key, ...describe(g), trailing: g.total > 1 ? `${g.total} hal` : undefined })),
  ];
  const shown = all ? rows : rows.slice(0, GROUP_LIMIT);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Dashboard" />
      {rows.length ? (
        <Section
          title="Perlu tindakan Anda"
          action={
            rows.length > GROUP_LIMIT ? (
              <Button variant="ghost" size="sm" aria-expanded={all} onClick={() => setAll(!all)}>
                {all ? "Tampilkan lebih sedikit" : `Lihat semua (${rows.length})`}
              </Button>
            ) : undefined
          }
        >
          <DataList>
            {shown.map((d) => (
              <DataListRow
                key={d.key}
                to={d.to}
                leading={<d.icon className="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />}
                title={d.title}
                meta={d.meta}
                trailing={d.trailing}
              />
            ))}
          </DataList>
        </Section>
      ) : null}
      {brands.length || Object.keys(query).length ? <CampaignSection board={board} brands={brands} query={query} /> : null}
      {costs?.total ? (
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
      ) : rows.length ? null : (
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
