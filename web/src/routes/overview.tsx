import { CircleCheckIcon, CircleIcon, PackageIcon, PlusIcon } from "lucide-react";
import { Link, redirect, useLoaderData, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { Monogram } from "@/design-system/components/monogram";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { Thumbnail } from "@/design-system/components/thumbnail";
import { Progress } from "@/design-system/ui/progress";
import { useBrandRoles, useIsClientViewer } from "@/lib/brand-roles";
import { calendarDate } from "@/lib/format";
import { termHint } from "@/messages";

export async function overviewLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [overview, campaigns, characters] = await Promise.all([
    api.GET("/brands/{brandId}/overview", { params: { path } }),
    api.GET("/brands/{brandId}/campaigns", { params: { path } }),
    api.GET("/brands/{brandId}/characters", { params: { path } }),
  ]);
  const failed = [overview, campaigns, characters].find((r) => !r.data);
  if (failed?.response.status === 401) throw redirect("/login");
  if (!overview.data || !campaigns.data || !characters.data) throw new Response(null, { status: failed?.response.status });
  return { ...overview.data, campaignList: campaigns.data.campaigns, characterList: characters.data.characters };
}

/** How many rows a panel shows before it points to the full page. */
const panelRows = 5;

/** The Brand's home: the setup a first Campaign needs, its Campaigns, Characters and SKUs, what is running, and what waits for QC. */
export function OverviewPage() {
  const o = useLoaderData<typeof overviewLoader>();
  const { brand } = o;
  // A Client Viewer sees Deliverables and status only: no setup, drafts, Variants in production or QC counts. The API's rules are unchanged.
  const viewer = useIsClientViewer(brand.id);
  const canConnectAccounts = useBrandRoles(brand.id).some((r) => r === "account_manager" || r === "publisher");
  // Campaigns still owing Deliverables come first, by deadline, so the row cap never hides the upcoming ones.
  const owing = (c: { deliverablesDelivered: number; deliverableTarget: number }) => c.deliverablesDelivered < c.deliverableTarget;
  const campaigns = [...o.campaignList].sort((a, b) => Number(owing(b)) - Number(owing(a)) || a.deadline.localeCompare(b.deadline));
  const delivered = campaigns.reduce((n, c) => n + c.deliverablesDelivered, 0);
  const target = campaigns.reduce((n, c) => n + c.deliverableTarget, 0);
  // In the order they can be done: locking a Character needs a Voice and two Scenes, and a claim may cover one SKU only.
  // A locked Character is proof of both, or came from the Agency with its own.
  const steps = [
    {
      key: "voice",
      done: o.hasVoice || o.hasLockedCharacter,
      title: "Tambah Voice",
      description: "Siapkan sampel suara WAV atau MP3 dan ElevenLabs voice ID-nya.",
      to: `/brands/${brand.id}/voices`,
      action: o.canManageCatalog ? "Tambah Voice" : undefined,
    },
    {
      key: "scenes",
      done: o.hasTestScenes || o.hasLockedCharacter,
      title: "Tambah dua Scene",
      description: `${termHint.scene} Siapkan dua gambar yang berbeda, PNG atau JPEG. Character diuji di keduanya sebelum dikunci.`,
      to: `/brands/${brand.id}/scenes`,
      action: o.canManageCatalog ? "Tambah Scene" : undefined,
    },
    {
      key: "character",
      done: o.hasLockedCharacter,
      title: "Buat dan kunci Character pertama",
      description: "Siapkan portrait utama, foto dari sudut lain, gambar uji tekstur kulit dan di kedua Scene, serta video uji lip-sync.",
      to: `/brands/${brand.id}/characters`,
      action: o.canManageCatalog ? "Buat Character" : undefined,
    },
    {
      key: "sku",
      done: o.hasSkuPhoto,
      title: "Tambah Product dan SKU dengan foto",
      description: "Siapkan foto produk yang jelas. Langkah ini selesai setelah satu SKU punya foto referensi.",
      to: o.skuList[0] ? `/brands/${brand.id}/skus/${o.skuList[0].id}` : `/brands/${brand.id}/products`,
      action: o.canManageCatalog ? (o.skuList[0] ? "Tambah foto SKU" : "Tambah Product") : undefined,
    },
    {
      key: "claim",
      done: o.hasClaim,
      title: "Catat klaim yang disetujui",
      description: "Siapkan teks klaim, sumbernya seperti hasil uji, dan masa berlakunya. Hanya klaim ini yang boleh diucapkan di video. Account Manager yang mencatatnya.",
      to: `/brands/${brand.id}/claims`,
      action: o.canManageCampaigns ? "Catat klaim" : undefined,
    },
    {
      key: "account",
      done: o.hasAccount,
      title: "Tambah akun media sosial",
      description: "Siapkan login Instagram Brand, atau nama akun Instagram atau TikTok untuk dicatat manual. Account Manager atau Publisher yang menghubungkannya.",
      to: `/brands/${brand.id}/settings`,
      action: canConnectAccounts ? "Tambah akun" : undefined,
    },
    {
      key: "approval",
      done: o.approvalReady,
      title: "Tetapkan Aturan persetujuan Brand",
      description: "Siapkan email Brand Approver untuk diundang ke Brand ini, lalu pilih siapa yang berwenang menyetujui video. Account Manager yang mengaturnya.",
      to: `/brands/${brand.id}/settings`,
      action: o.canManageCampaigns ? "Atur persetujuan" : undefined,
    },
    {
      key: "campaign",
      done: o.campaigns > 0,
      title: "Buat Campaign pertama",
      description: "Siapkan brief, audiens, channel, durasi target, CTA, Character default, dan SKU. Account Manager yang membuatnya.",
      to: `/brands/${brand.id}/campaigns`,
      action: o.canManageCampaigns ? "Buat Campaign" : undefined,
    },
  ];
  const ready = steps.every((s) => s.done);
  const firstActionable = steps.find((s) => !s.done && s.action);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: "/brands", label: "Brand saya" }}
        leading={<Monogram id={brand.id} name={brand.name} className="size-16 rounded-[0.875rem] text-[1.375rem]" />}
        title={brand.name}
        description={viewer ? "Ringkasan Brand: Campaign dan kemajuan Deliverable-nya." : "Ringkasan Brand: Campaign, Character, Product, Variant dalam produksi, dan Take yang menunggu QC."}
        actions={
          o.canManageCampaigns && o.campaigns > 0 ? (
            <Button className="max-md:h-11" render={<Link to={`/brands/${brand.id}/campaigns`} />}>
              <PlusIcon data-icon="inline-start" />
              Buat Campaign
            </Button>
          ) : undefined
        }
      />
      {!ready && !viewer ? (
        <Section title="Siapkan Brand ini">
          <DataList>
            {steps.map((s) => (
              <DataListRow
                key={s.key}
                title={
                  <span className="flex items-center gap-2">
                    {s.done ? <CircleCheckIcon className="size-5 shrink-0 text-success" aria-hidden="true" /> : <CircleIcon className="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />}
                    <span className="sr-only">{s.done ? "Selesai: " : "Belum: "}</span>
                    {s.title}
                  </span>
                }
                meta={s.description}
                trailing={
                  s.done || !s.action ? null : (
                    <Button variant={s === firstActionable ? "default" : "outline"} className="max-md:h-11" render={<Link to={s.to} />}>
                      {s.action}
                    </Button>
                  )
                }
              />
            ))}
          </DataList>
        </Section>
      ) : null}
      <StatGrid>
        <StatTile label="Campaign" value={campaigns.length} />
        {viewer ? (
          <StatTile label="Deliverable selesai" value={`${delivered} dari ${target}`} />
        ) : (
          <>
            <StatTile label="Character" value={o.characterList.length} />
            <StatTile label="SKU" value={o.skus} />
            <StatTile label="Variant dalam produksi" value={o.variantsInProduction} />
            <StatTile label="Take menunggu QC" value={o.takesWaitingForQc} />
          </>
        )}
      </StatGrid>
      <Section title="Campaign" action={<SeeAll to={`/brands/${brand.id}/campaigns`} shown={Math.min(campaigns.length, panelRows)} total={campaigns.length} label="Campaign" />}>
        {campaigns.length === 0 ? (
          <EmptyState title="Belum ada Campaign" description="Campaign dengan tenggat dan kemajuan Deliverable-nya tampil di sini." />
        ) : (
          <DataList>
            {campaigns.slice(0, panelRows).map((c) => (
              <DataListRow
                key={c.id}
                to={`/brands/${brand.id}/campaigns/${c.id}`}
                title={c.name}
                meta={
                  <>
                    <span className="block">Tenggat {calendarDate(c.deadline)}</span>
                    <Progress value={c.deliverableTarget > 0 ? Math.min(100, Math.round((c.deliverablesDelivered / c.deliverableTarget) * 100)) : 0} aria-label={`Kemajuan Deliverable ${c.name}`} className="mt-1.5 max-w-64" />
                  </>
                }
                trailing={
                  viewer ? (
                    <span className="flex flex-col items-end gap-1.5">
                      {`${c.deliverablesDelivered} dari ${c.deliverableTarget} Deliverable`}
                      <StatusBadge tone={owing(c) ? "info" : "pass"}>{owing(c) ? "Berjalan" : "Selesai"}</StatusBadge>
                    </span>
                  ) : (
                    `${c.deliverablesDelivered} dari ${c.deliverableTarget} Deliverable`
                  )
                }
              />
            ))}
          </DataList>
        )}
      </Section>
      {viewer ? null : (
        <>
          <div className="grid gap-6 lg:grid-cols-2">
            <Section title="Character" action={<SeeAll to={`/brands/${brand.id}/characters`} shown={Math.min(o.characterList.length, panelRows)} total={o.characterList.length} label="Character" />}>
              {o.characterList.length === 0 ? (
                <EmptyState title="Belum ada Character" description="Character dengan potret dan status kuncinya tampil di sini." />
              ) : (
                <DataList>
                  {o.characterList.slice(0, panelRows).map((c) => {
                    const latest = c.versions[0]!;
                    return (
                      <DataListRow
                        key={c.id}
                        to={`/brands/${brand.id}/characters/${c.id}`}
                        leading={
                          <Thumbnail
                            src={latest.master ? `/api/v1/brands/${brand.id}/characters/${c.id}/versions/${latest.version}/images/${latest.master.id}/preview` : undefined}
                            alt="" // the name beside it says who it is
                            fallback={c.name.slice(0, 2).toUpperCase()}
                          />
                        }
                        title={c.name}
                        meta={`Versi ${latest.version}`}
                        trailing={<StatusBadge tone={latest.locked ? "pass" : "waiting"}>{latest.locked ? "Terkunci" : "Draf"}</StatusBadge>}
                      />
                    );
                  })}
                </DataList>
              )}
            </Section>
            <Section title="Product dan SKU" action={<SeeAll to={`/brands/${brand.id}/products`} shown={o.skuList.length} total={o.skus} label="SKU" />}>
              {o.skuList.length === 0 ? (
                <EmptyState title="Belum ada SKU" description="SKU dengan gambar referensinya tampil di sini." />
              ) : (
                <DataList>
                  {o.skuList.map((k) => (
                    <DataListRow
                      key={k.id}
                      to={`/brands/${brand.id}/skus/${k.id}`}
                      leading={
                        <Thumbnail
                          src={k.referenceVersion > 0 ? `/api/v1/brands/${brand.id}/skus/${k.id}/references/${k.referenceVersion}/preview` : undefined}
                          alt=""
                          fallback={<PackageIcon className="size-5" aria-hidden="true" />}
                        />
                      }
                      title={k.name}
                      meta={k.productName}
                    />
                  ))}
                </DataList>
              )}
            </Section>
          </div>
          <Section title="Variant dalam produksi">
            {o.variants.length === 0 ? (
              <EmptyState title="Belum ada Variant dalam produksi" description="Variant yang Storyboard-nya sudah dikunci dan belum punya Video Version tampil di sini." />
            ) : (
              <DataList>
                {o.variants.map((v) => (
                  <DataListRow
                    key={v.id}
                    to={`/brands/${brand.id}/campaigns/${v.campaignId}/storyboards/${v.adId}?variant=${v.id}`}
                    title={v.coreMessage}
                    meta={`${v.campaignName}, Variant ${v.position}`}
                    trailing={<StatusBadge tone="info">Produksi</StatusBadge>}
                  />
                ))}
              </DataList>
            )}
          </Section>
        </>
      )}
    </div>
  );
}

/** Links a panel to its full page when the panel shows fewer rows than there are. */
function SeeAll({ to, shown, total, label }: { to: string; shown: number; total: number; label: string }) {
  if (total <= shown) return null;
  return (
    <Button variant="ghost" size="sm" className="max-md:h-11" render={<Link to={to} />}>
      Lihat semua {total} {label}
    </Button>
  );
}
