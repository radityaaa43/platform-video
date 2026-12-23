import { PlusIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { CostLabel, hasCost } from "@/design-system/components/cost-label";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Button } from "@/design-system/ui/button";
import { calendarDate } from "@/lib/format";
import { CampaignDialog } from "@/routes/campaign-dialog";
import { channelsText, loadCampaignOptions, saveCampaign, type CampaignResult } from "@/routes/campaign-form";

export async function campaignsLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const { data, response } = await api.GET("/brands/{brandId}/campaigns", { params: { path } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return { ...data, options: await loadCampaignOptions(path.brandId, data.canManage) };
}

export async function campaignsAction({ params, request }: ActionFunctionArgs): Promise<CampaignResult> {
  return saveCampaign(Number(params.brandId), await request.formData());
}

/** A Brand's Campaigns with their briefs. Without `canManage` the page is read-only: no change control is rendered. */
export function CampaignsPage() {
  const { brand, canManage, campaigns, options } = useLoaderData<typeof campaignsLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Campaign"
        description={
          canManage
            ? `Brief, tenggat, dan Deliverable yang dijanjikan untuk ${brand.name}. Setiap Campaign memilih satu Character default dan sekumpulan SKU.`
            : `Anda hanya bisa melihat Campaign milik ${brand.name}.`
        }
        actions={
          canManage ? (
            <CampaignDialog
              title="Buat Campaign"
              description={`Campaign baru dibuat di ${brand.name}. Brief ini diikuti semua Variant-nya.`}
              submitLabel="Simpan Campaign"
              savedMessage="Campaign tersimpan."
              options={options}
              trigger={
                <Button className="max-md:h-11">
                  <PlusIcon data-icon="inline-start" />
                  Buat Campaign
                </Button>
              }
            />
          ) : undefined
        }
      />

      {campaigns.length === 0 ? (
        <EmptyState
          title="Belum ada Campaign"
          description={canManage ? "Campaign yang Anda buat akan tampil di sini, lengkap dengan tenggat dan jumlah Deliverable." : "Campaign yang dibuat Account Manager akan tampil di sini."}
        />
      ) : (
        <DataList>
          {campaigns.map((c) => (
            <DataListRow
              key={c.id}
              to={`/brands/${brand.id}/campaigns/${c.id}`}
              title={c.name}
              meta={
                <>
                  <span className="block truncate">{c.goal}</span>
                  <span className="block">
                    Tenggat {calendarDate(c.deadline)}, {channelsText(c.channels)}, {c.targetDurationSeconds} detik
                  </span>
                  {hasCost(c.cost) ? (
                    <span className="block">
                      <CostLabel totals={c.cost} />
                    </span>
                  ) : null}
                </>
              }
              trailing={`${c.deliverablesDelivered} dari ${c.deliverableTarget} Deliverable`}
            />
          ))}
        </DataList>
      )}
    </div>
  );
}
