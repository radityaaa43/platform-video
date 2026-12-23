import { PencilIcon, PlusIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { CostLabel, hasCost } from "@/design-system/components/cost-label";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoCard, VideoCardGrid } from "@/design-system/components/video-card";
import { Button } from "@/design-system/ui/button";
import { useIsReadOnly } from "@/lib/brand-roles";
import { money } from "@/lib/money";
import { CampaignDialog } from "@/routes/campaign-dialog";
import { adProgress, variantFacts, variantStage } from "@/routes/storyboard-form";
import { StoryboardDialog } from "@/routes/storyboard-dialog";
import { channelsText, characterLabel, formatDeadline, languageLabels, loadCampaignOptions, saveCampaign, type CampaignResult } from "@/routes/campaign-form";

export async function campaignLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const { data, response } = await api.GET("/brands/{brandId}/campaigns/{campaignId}", { params: { path: { ...path, campaignId: Number(params.campaignId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  const path2 = { ...path, campaignId: Number(params.campaignId) };
  const [options, ads] = await Promise.all([loadCampaignOptions(path.brandId, data.canManage), api.GET("/brands/{brandId}/campaigns/{campaignId}/ads", { params: { path: path2 } })]);
  if (ads.response.status === 401) throw redirect("/login");
  if (!ads.data) throw new Response(null, { status: ads.response.status });
  return { ...data, options, storyboards: ads.data };
}

export async function campaignAction({ params, request }: ActionFunctionArgs): Promise<CampaignResult> {
  return saveCampaign(Number(params.brandId), await request.formData(), Number(params.campaignId));
}

/** One Campaign: its brief, deadline, Deliverables, default Character and SKUs. Read-only without `canManage`. */
export function CampaignPage() {
  const { brand, canManage, campaign: c, options, storyboards } = useLoaderData<typeof campaignLoader>();
  const readOnly = useIsReadOnly(brand.id);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}/campaigns`, label: "Campaign" }}
        title={c.name}
        description={`Campaign ${brand.name}, tenggat ${formatDeadline(c.deadline)}, target ${c.targetDurationSeconds} detik.`}
        actions={
          storyboards?.canManage || canManage ? (
            <>
              {storyboards?.canManage ? (
                <StoryboardDialog
                  brandId={brand.id}
                  campaignId={c.id}
                  estimate={storyboards.estimate}
                  trigger={
                    <Button className="max-md:h-11">
                      <PlusIcon data-icon="inline-start" />
                      Buat Storyboard
                    </Button>
                  }
                />
              ) : null}
              {canManage ? (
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
              ) : null}
            </>
          ) : undefined
        }
      />

      <StatGrid>
        <StatTile label="Deliverable" value={`${c.deliverablesDelivered} dari ${c.deliverableTarget}`} hint="Terkirim dari yang dijanjikan" />
        {c.cost ? (
          <>
            <StatTile label="Biaya Campaign" value={money(c.cost.actualMicros)} hint={`Perkiraan ${money(c.cost.estimatedMicros)}. Hanya informasi.`} />
            <StatTile label="Shot bersama" value={money(c.cost.sharedShots.actualMicros)} hint="Dicatat sekali, sudah termasuk dalam biaya Campaign" />
            <StatTile label="Automated QC" value={money(c.cost.automatedQC.actualMicros)} hint={`Perkiraan ${money(c.cost.automatedQC.estimatedMicros)}, sudah termasuk dalam biaya Campaign`} />
          </>
        ) : null}
      </StatGrid>

      <Section title="Storyboard">
        {!storyboards || storyboards.ads.length === 0 ? (
          <EmptyState
            title="Belum ada Storyboard"
            description={storyboards?.canManage ? "Buat Storyboard untuk menulis satu Ad dengan beberapa Variant dari pesan inti yang sama." : "Storyboard yang disusun Editor akan tampil di sini."}
          />
        ) : (
          <div className="flex flex-col gap-8">
            {storyboards.ads.map((a) => {
              const progress = adProgress(a.variants, storyboards.canManage);
              return (
                <div key={a.id} className="flex flex-col gap-3">
                  <DataList>
                    <DataListRow
                      to={`/brands/${brand.id}/campaigns/${c.id}/storyboards/${a.id}`}
                      title={a.coreMessage}
                      trailing={<StatusBadge tone={progress.tone}>{progress.label}</StatusBadge>}
                      meta={
                        <>
                          {readOnly ? null : <span className="block">{progress.next}</span>}
                          {`${a.variants.length} Variant, target ${c.targetDurationSeconds} detik`}
                          {hasCost(a.cost) ? (
                            <>
                              {" · "}
                              <CostLabel totals={a.cost} />
                              {a.cost.sharedShots.actualMicros > 0 ? ` (Shot bersama ${money(a.cost.sharedShots.actualMicros)})` : null}
                            </>
                          ) : null}
                        </>
                      }
                    />
                  </DataList>
                  <VideoCardGrid>
                    {a.variants.map((v) => {
                      const stage = variantStage(v);
                      return (
                        <VideoCard
                          key={v.id}
                          to={`/brands/${brand.id}/campaigns/${c.id}/storyboards/${a.id}?variant=${v.id}&tab=${stage.tab}`}
                          poster={v.video?.posterUrl}
                          title={`Variant ${v.position}`}
                          meta={v.video ? `Video Version ${v.video.version}` : `${v.shots} Shot, ${v.totalSeconds} detik`}
                          badge={<StatusBadge tone={stage.tone}>{stage.label}</StatusBadge>}
                          facts={variantFacts(v)}
                        />
                      );
                    })}
                  </VideoCardGrid>
                </div>
              );
            })}
          </div>
        )}
      </Section>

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
