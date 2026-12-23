import { BellIcon, CalendarClockIcon, CirclePauseIcon, CircleQuestionMarkIcon, ClapperboardIcon, ClipboardCheckIcon, FilmIcon, ListChecksIcon, LockIcon, PencilIcon, PlusIcon, SendIcon, Trash2Icon, TriangleAlertIcon, UploadIcon } from "lucide-react";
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
import { calendarDate, money } from "@/lib/format";
import { groupWork, workLink, type WorkGroup, type WorkItem } from "@/lib/work-groups";
import type { appLoader } from "@/routes/app-layout";
import { channelLabel, retryIsSafe } from "@/routes/publication-form";

/** Rows shown before "Lihat semua". */
const GROUP_LIMIT = 5;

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
      return `${n} Video Version melewati batas hapus permanen`;
    case "campaign_without_storyboard":
      return "Belum ada Storyboard";
    case "take_to_select":
      return `${n} Shot menunggu Anda memilih Take`;
    case "package_to_submit":
      return `${n} paket posting belum diajukan`;
    case "package_to_decide":
      return "menunggu keputusan Anda";
    case "revision_requested":
      return `${n} paket posting perlu direvisi`;
    case "package_to_schedule":
      return `${n} paket posting siap dijadwalkan`;
    case "publication_uncertain":
      return "Hasil kiriman belum diketahui";
    case "publication_hold":
      return `${n} posting ditahan`;
    case "manual_upload":
      return `${n} unggahan TikTok belum dicatat`;
    case "takedown_task":
      return `${n} posting harus diturunkan`;
  }
};

const icons: Record<WorkItem["kind"], typeof LockIcon> = {
  take_qc: ClipboardCheckIcon,
  final_video_qc: ClapperboardIcon,
  storyboard_draft: LockIcon,
  shot_without_pass: FilmIcon,
  notification: BellIcon,
  purge_overdue: Trash2Icon,
  campaign_without_storyboard: PlusIcon,
  take_to_select: ListChecksIcon,
  package_to_submit: SendIcon,
  package_to_decide: ClipboardCheckIcon,
  revision_requested: PencilIcon,
  package_to_schedule: CalendarClockIcon,
  publication_uncertain: CircleQuestionMarkIcon,
  publication_hold: CirclePauseIcon,
  manual_upload: UploadIcon,
  takedown_task: TriangleAlertIcon,
};

/** One row: a Campaign with what waits in it, the QC or publishing job of a Brand, a package to decide, or a post with an unknown result. */
function describe(g: WorkGroup) {
  const { first } = g;
  const sums = new Map<WorkItem["kind"], { item: WorkItem; count: number }>();
  for (const i of g.items) sums.set(i.kind, { item: i, count: (sums.get(i.kind)?.count ?? 0) + i.count });
  const text = [...sums.values()].map((s) => phrase(s.item, s.count)).join(", ");
  const row = { icon: icons[first.kind], to: workLink(g) };
  // Which package: only a row that stands for one can say.
  const pack = first.channel && g.items.length === 1 ? `${first.campaignName}, ${channelLabel[first.channel]} @${first.accountHandle}` : undefined;
  if (first.kind === "package_to_decide") return { ...row, title: first.coreMessage, meta: `${g.brandName}, ${pack}, ${text}` };
  if (first.kind === "publication_uncertain") return { ...row, title: text, meta: `${g.brandName}, ${pack}, Variant ${first.variantPosition}. ${retryIsSafe}` };
  if (g.campaignId) return { ...row, title: g.campaignName, meta: `${g.brandName}, ${text}` };
  return { ...row, title: text, meta: pack ? `${g.brandName}, ${pack}` : g.brandName };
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
  return { costs: clients?.data ?? null, board: board.data ?? null, brands: brands.data?.brands ?? [], query };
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
            <FieldDescription>Ada posting yang ditahan atau harus diturunkan.</FieldDescription>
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
              hint="Satu per Variant, berapa pun paket posting dan channel-nya"
              to={`/dashboard/deliverables${search}`}
            />
            <StatTile label="Post tayang" value={board.totals.publishedPosts} hint="Dihitung terpisah dari Deliverable" to={`/dashboard/posts${search}`} />
          </StatGrid>
          {board.campaigns.length ? (
            <DataList>
              {board.campaigns.map((c) => (
                <DataListRow
                  key={c.id}
                  to={`/brands/${c.brandId}/campaigns/${c.id}`}
                  title={c.name}
                  meta={`${c.clientName}, ${c.brandName}, tenggat ${calendarDate(c.deadline)}, ${c.deliverablesDelivered} dari ${c.deliverableTarget} Deliverable`}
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
  const { costs, board, brands, query } = useLoaderData<typeof dashboardLoader>();
  const queue = app?.workQueue;
  const [all, setAll] = useState(false);
  const groups = queue ? groupWork(queue, Boolean(app?.brands.some((b) => b.roles.includes("qc_reviewer")))) : [];
  const rows = groups.map((g) => ({ key: g.key, ...describe(g), trailing: g.total > 1 ? `${g.total} hal` : undefined }));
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
