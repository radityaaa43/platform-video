import { Form, Link, redirect, useLoaderData, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { Button } from "@/design-system/ui/button";
import { Field, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { metricLabel, metricValue } from "@/routes/post-form";
import { periodLabel, readPeriod, type Period } from "@/routes/performance-report-form";
import { channelLabel } from "@/routes/publication-form";

/** The period is in the address, so a report can be linked and reloaded; the API reads it as two Jakarta days. */
export async function performanceReportLoader({ params, request }: LoaderFunctionArgs) {
  const selected = readPeriod(new URL(request.url).searchParams);
  const { data, response } = await api.GET("/brands/{brandId}/performance-report", {
    params: { path: { brandId: Number(params.brandId) }, query: { from: selected.from, to: selected.to } },
  });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return { ...data, selected };
}

const dayFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeZone: "Asia/Jakarta" });
const whenFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
/** A moment as the Jakarta day it fell on, the same calendar the period is read in. */
const day = (iso: string) => dayFormat.format(new Date(iso));
/** A period's date (YYYY-MM-DD); noon keeps it on its own day whatever the zone. */
const periodDay = (date: string) => dayFormat.format(new Date(`${date}T12:00:00+07:00`));
const isLink = (id: string) => /^https:\/\//.test(id);

const presets: Exclude<Period, "custom">[] = ["7d", "30d", "month"];

/** The latest reading of each metric of the Brand's Posts in a period, by Variant then channel. Nothing here is cost or a total. */
export function PerformanceReportPage() {
  const { brand, variants, deliverableCount, postCount, selected } = useLoaderData<typeof performanceReportLoader>();
  return (
    <div className="flex w-full flex-col gap-10">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Performance Report"
        description="Angka terbaru tiap metrik pada periode yang dipilih, per Variant lalu per channel. Angka dari channel berbeda tidak pernah dijumlahkan."
      />

      <Section title="Periode">
        <div className="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
          <nav aria-label="Pilihan periode" className="flex flex-wrap gap-2">
            {presets.map((p) => (
              <Button key={p} variant={selected.period === p ? "secondary" : "outline"} className="max-md:h-11" render={<Link to={`?period=${p}`} aria-current={selected.period === p ? "true" : undefined} />}>
                {periodLabel[p]}
              </Button>
            ))}
          </nav>
          <Form method="get" className="flex flex-wrap items-end gap-3">
            <input type="hidden" name="period" value="custom" />
            <Field className="w-auto">
              <FieldLabel htmlFor="report-from">Dari</FieldLabel>
              <Input id="report-from" name="from" type="date" required defaultValue={selected.from} key={`from-${selected.from}`} className="max-md:h-11" />
            </Field>
            <Field className="w-auto">
              <FieldLabel htmlFor="report-to">Sampai</FieldLabel>
              <Input id="report-to" name="to" type="date" required defaultValue={selected.to} key={`to-${selected.to}`} className="max-md:h-11" />
            </Field>
            <Button type="submit" variant={selected.period === "custom" ? "secondary" : "outline"} className="max-md:h-11">
              Terapkan
            </Button>
          </Form>
        </div>
        <p className="text-meta text-muted-foreground">
          Periode terpilih: {periodDay(selected.from)} sampai {periodDay(selected.to)}, dibaca menurut hari di Jakarta.
        </p>
      </Section>

      <Section title="Ringkasan">
        <StatGrid>
          <StatTile label="Deliverable" value={deliverableCount} hint="Variant yang punya Post, berapa pun jumlah Post-nya" />
          <StatTile label="Post" value={postCount} hint="Semua channel" />
        </StatGrid>
      </Section>

      {variants.length === 0 ? (
        <EmptyState
          title="Belum ada Post pada periode ini"
          description="Post yang tayang atau punya angka yang diukur dalam periode ini akan muncul di sini. Pilih periode lain untuk melihat yang sebelumnya."
        />
      ) : (
        variants.map(({ variant, channels }) => (
          <Section key={variant.id} title={variant.coreMessage}>
            <p className="-mt-1 text-meta text-muted-foreground">
              {variant.campaignName}, Variant {variant.position}
            </p>
            {channels.map((c) => (
              <div key={c.channel} className="flex flex-col gap-4">
                <h3 className="font-semibold">{channelLabel[c.channel]}</h3>
                <div className="flex flex-col divide-y">
                  {c.posts.map((p) => (
                    <article key={p.id} aria-label={`${channelLabel[p.channel]} @${p.handle}, tayang ${day(p.publishedAt)}`} className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0">
                      <p className="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-meta text-muted-foreground">
                        <span className="font-semibold text-foreground">@{p.handle}</span>
                        <span>Tayang {day(p.publishedAt)}</span>
                        {p.lastSyncedAt && <span>Sinkron terakhir {whenFormat.format(new Date(p.lastSyncedAt))}</span>}
                        {isLink(p.externalPostId) ? (
                          <a href={p.externalPostId} target="_blank" rel="noreferrer" className="inline-flex items-center text-primary underline underline-offset-4 max-md:min-h-11">
                            Buka postingan<span className="sr-only"> {channelLabel[p.channel]} @{p.handle}</span>
                          </a>
                        ) : (
                          <span className="break-all">ID postingan {p.externalPostId}</span>
                        )}
                      </p>
                      <StatGrid>
                        {p.metrics.map(({ metric, reading }) => (
                          <StatTile
                            key={metric}
                            label={metricLabel[metric]}
                            value={reading?.value == null ? undefined : `${metricValue(reading.value)}${metric === "completion_rate" ? "%" : ""}`}
                            unavailable="Belum tersedia"
                            hint={reading ? `${reading.source === "manual" ? "Manual" : "API"}, diukur ${whenFormat.format(new Date(reading.measuredAt))}` : "Belum ada pembacaan pada periode ini"}
                          />
                        ))}
                      </StatGrid>
                    </article>
                  ))}
                </div>
              </div>
            ))}
          </Section>
        ))
      )}
    </div>
  );
}
