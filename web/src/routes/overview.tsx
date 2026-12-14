import { CircleCheckIcon, CircleIcon } from "lucide-react";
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

export async function overviewLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/overview", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The Brand's home: the setup a first Campaign needs, what is running, and what waits for QC. */
export function OverviewPage() {
  const o = useLoaderData<typeof overviewLoader>();
  const { brand } = o;
  const steps = [
    {
      key: "character",
      done: o.hasLockedCharacter,
      title: "Buat Character pertama",
      description: "Character harus terkunci supaya bisa dipakai Campaign. Siapkan portrait utama dan Voice-nya.",
      to: `/brands/${brand.id}/characters`,
      action: o.canManageCatalog ? "Buat Character" : "Lihat Character",
    },
    {
      key: "sku",
      done: o.skus > 0,
      title: "Tambah Product dan SKU",
      description: "Setiap SKU punya Product Reference Pack sendiri.",
      to: `/brands/${brand.id}/products`,
      action: o.canManageCatalog ? "Tambah Product" : "Lihat Product",
    },
    {
      key: "campaign",
      done: o.campaigns > 0,
      title: "Buat Campaign pertama",
      description: "Brief, audiens, channel, durasi target, CTA, Character default, dan SKU. Account Manager yang membuatnya.",
      to: `/brands/${brand.id}/campaigns`,
      action: o.canManageCampaigns ? "Buat Campaign" : "Lihat Campaign",
    },
  ];
  const current = steps.find((s) => !s.done);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: "/brands", label: "Brand saya" }}
        leading={<Monogram id={brand.id} name={brand.name} className="size-16 rounded-[0.875rem] text-[1.375rem]" />}
        title={brand.name}
        description="Ringkasan Brand: persiapan, Variant yang sedang berjalan, dan Take yang menunggu QC."
      />
      {current ? (
        <Section title="Siapkan Brand ini">
          <DataList>
            {steps.map((s) => (
              <DataListRow
                key={s.key}
                leading={s.done ? <CircleCheckIcon className="size-5 text-success" aria-hidden="true" /> : <CircleIcon className="size-5 text-muted-foreground" aria-hidden="true" />}
                title={
                  <>
                    <span className="sr-only">{s.done ? "Selesai: " : "Belum: "}</span>
                    {s.title}
                  </>
                }
                meta={s.description}
                trailing={
                  s.done ? null : (
                    <Button variant={s === current ? "default" : "outline"} className="max-md:h-11" render={<Link to={s.to} />}>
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
        <StatTile label="Campaign" value={o.campaigns} />
        <StatTile label="Variant dalam produksi" value={o.variantsInProduction} />
        <StatTile label="Take menunggu QC" value={o.takesWaitingForQc} />
      </StatGrid>
      <Section title="Variant berjalan">
        {o.variants.length === 0 ? (
          <EmptyState title="Belum ada Variant berjalan" description="Variant yang masih berupa draf atau sedang diproduksi tampil di sini." />
        ) : (
          <DataList>
            {o.variants.map((v) => (
              <DataListRow
                key={v.id}
                to={`/brands/${brand.id}/campaigns/${v.campaignId}/storyboards/${v.adId}?variant=${v.id}`}
                title={v.coreMessage}
                meta={`${v.campaignName}, Variant ${v.position}`}
                trailing={<StatusBadge tone={v.locked ? "info" : "neutral"}>{v.locked ? "Produksi" : "Draf"}</StatusBadge>}
              />
            ))}
          </DataList>
        )}
      </Section>
    </div>
  );
}
