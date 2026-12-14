import { PencilIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { CampaignDialog } from "@/routes/campaign-dialog";
import { channelsText, characterLabel, formatDeadline, languageLabels, saveCampaign, type CampaignOptions, type CampaignResult } from "@/routes/campaign-form";

const noOptions: CampaignOptions = { characters: [], skus: [] };

export async function campaignLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const { data, response } = await api.GET("/brands/{brandId}/campaigns/{campaignId}", { params: { path: { ...path, campaignId: Number(params.campaignId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  const options = data.canManage ? (await api.GET("/brands/{brandId}/campaigns/options", { params: { path } })).data : undefined;
  return { ...data, options: options ?? noOptions };
}

export async function campaignAction({ params, request }: ActionFunctionArgs): Promise<CampaignResult> {
  return saveCampaign(Number(params.brandId), await request.formData(), Number(params.campaignId));
}

/** One Campaign: its brief, deadline, Deliverables, default Character and SKUs. Read-only without `canManage`. */
export function CampaignPage() {
  const { brand, canManage, campaign: c, options } = useLoaderData<typeof campaignLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}/campaigns`, label: "Campaign" }}
        title={c.name}
        description={`Campaign ${brand.name}, tenggat ${formatDeadline(c.deadline)}.`}
        actions={
          canManage ? (
            <CampaignDialog
              title="Ubah brief Campaign"
              description="Perubahan berlaku untuk Variant yang dibuat sesudahnya."
              submitLabel="Simpan perubahan"
              savedMessage="Perubahan tersimpan."
              options={options}
              from={c}
              trigger={
                <Button variant="outline" className="max-md:h-11">
                  <PencilIcon data-icon="inline-start" />
                  Ubah brief
                </Button>
              }
            />
          ) : undefined
        }
      />

      <StatGrid>
        <StatTile label="Deliverable" value={`${c.deliverablesDelivered} dari ${c.deliverableTarget}`} hint="Terkirim dari yang dijanjikan" />
        <StatTile label="Tenggat" value={formatDeadline(c.deadline)} />
        <StatTile label="Durasi target" value={`${c.targetDurationSeconds} detik`} />
      </StatGrid>

      <Section title="Brief">
        <DetailList
          items={[
            { label: "Tujuan", value: c.goal },
            { label: "Audiens", value: c.audience },
            { label: "Channel", value: channelsText(c.channels) },
            { label: "Bahasa", value: languageLabels[c.language] ?? c.language },
            { label: "Tone", value: c.tone },
            { label: "CTA", value: c.cta },
          ]}
        />
      </Section>

      <Section title="Character default">
        <DataList>
          <DataListRow
            title={characterLabel(c.defaultCharacter)}
            meta="Versi terkunci yang dipakai semua Variant"
            trailing={<StatusBadge tone="pass">Terkunci</StatusBadge>}
          />
        </DataList>
      </Section>

      <Section title="SKU">
        <DataList>
          {c.skus.map((k) => (
            <DataListRow key={k.id} to={`/brands/${brand.id}/skus/${k.id}`} title={k.name} meta={k.productName} />
          ))}
        </DataList>
      </Section>
    </div>
  );
}
