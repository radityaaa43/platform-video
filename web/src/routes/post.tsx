import { useEffect } from "react";
import { redirect, useFetcher, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DetailList } from "@/design-system/components/detail-list";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatGrid, StatTile } from "@/design-system/components/stat-tile";
import { Button } from "@/design-system/ui/button";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { toast } from "@/design-system/ui/sonner";
import { channelLabel } from "@/routes/publication-form";
import { fieldValue, metricLabel, metrics, metricsErrors, metricValue, readMetrics, type Metric, type MetricsResult } from "@/routes/post-form";

export async function postLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/posts/{intentId}", { params: { path: { brandId: Number(params.brandId), intentId: Number(params.postId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** Saves one manual entry of metrics. */
export async function postAction({ params, request }: ActionFunctionArgs): Promise<MetricsResult> {
  const read = readMetrics(await request.formData());
  if ("errors" in read) return read;
  const { error, response } = await api.POST("/brands/{brandId}/posts/{intentId}/metric-snapshots", {
    params: { path: { brandId: Number(params.brandId), intentId: Number(params.postId) } },
    body: read.body,
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { errors: metricsErrors(error) } : { ok: true };
}

const whenFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
const when = (iso: string) => whenFormat.format(new Date(iso));

/** The Post is live; for TikTok its ID is the link of the upload proof. */
const isLink = (id: string) => /^https:\/\//.test(id);

/** One Post of a Brand: where it is live and the latest reading of each metric, and for the people who enter them, the form. */
export function PostPage() {
  const { brand, canEnterMetrics, post, metrics: readings } = useLoaderData<typeof postLoader>();
  return (
    <div className="flex w-full flex-col gap-10">
      <PageHeader
        back={{ to: `/brands/${brand.id}/publication`, label: "Publikasi" }}
        title={post.variant.coreMessage}
        description={`${channelLabel[post.account.channel]} @${post.account.handle}, ${post.variant.campaignName}, Variant ${post.variant.position}`}
      />

      <Section title="Postingan">
        <DetailList
          items={[
            { label: "Akun", value: `${channelLabel[post.account.channel]} @${post.account.handle}` },
            { label: "Tayang sejak", value: post.publishedAt ? when(post.publishedAt) : "-" },
            {
              label: "Tautan atau ID postingan",
              value: post.externalPostId && isLink(post.externalPostId) ? (
                <a href={post.externalPostId} target="_blank" rel="noreferrer" className="underline underline-offset-4">
                  {post.externalPostId}
                </a>
              ) : (
                post.externalPostId
              ),
            },
            { label: "Campaign", value: post.variant.campaignName },
          ]}
        />
      </Section>

      <Section title="Metrik terbaru">
        <StatGrid>
          {readings.map(({ metric, reading }) => (
            <StatTile
              key={metric}
              label={metricLabel[metric]}
              value={reading?.value == null ? undefined : `${metricValue(reading.value)}${metric === "completion_rate" ? "%" : ""}`}
              unavailable="Belum tersedia"
              hint={reading ? `${reading.source === "manual" ? "Manual" : "API"}, diukur ${when(reading.measuredAt)}${reading.enteredBy ? `, oleh ${reading.enteredBy}` : ""}` : "Belum ada pembacaan"}
            />
          ))}
        </StatGrid>
      </Section>

      {canEnterMetrics ? (
        <Section title="Catat metrik">
          <MetricForm readings={readings} />
        </Section>
      ) : null}
    </div>
  );
}

/** The current time as a datetime-local field reads it, in the person's own zone. */
const localNow = () => {
  const now = new Date();
  now.setMinutes(now.getMinutes() - now.getTimezoneOffset());
  return now.toISOString().slice(0, 16);
};

type Readings = { metric: Metric; reading: { value: number | null; recordedAt: string } | null }[];

function MetricForm({ readings }: { readings: Readings }) {
  const fetcher = useFetcher<MetricsResult>();
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const errors = result && "errors" in result ? result.errors : {};
  const saved = result && "ok" in result;
  useEffect(() => {
    if (saved) toast("Metrik disimpan.");
  }, [saved]);
  const props = (name: keyof typeof errors) => (errors[name] ? { "aria-invalid": true, "aria-describedby": `metric-${name}-error` } : {});
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      {/* A new key after a save starts the fields again from the readings it just made; a refused save keeps what was typed. */}
      <FieldGroup key={readings.map((r) => r.reading?.recordedAt ?? "-").join()}>
        <Field data-invalid={errors.measuredAt ? true : undefined}>
          <FieldLabel htmlFor="metric-measured-at">Waktu pengukuran</FieldLabel>
          <Input id="metric-measured-at" name="measuredAt" type="datetime-local" defaultValue={localNow()} className="max-md:h-11 md:max-w-64" {...props("measuredAt")} />
          <FieldDescription>Kapan angka-angka ini dibaca dari TikTok atau Instagram. Entri terlambat tetap ditaruh pada waktu ini.</FieldDescription>
          {errors.measuredAt ? <FieldError id="metric-measuredAt-error">{errors.measuredAt}</FieldError> : null}
        </Field>
        <div className="grid gap-x-6 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
          {metrics.map((m) => (
            <Field key={m} data-invalid={errors[m] ? true : undefined}>
              <FieldLabel htmlFor={`metric-${m}`}>{metricLabel[m]}</FieldLabel>
              <Input
                id={`metric-${m}`}
                name={m}
                type="text"
                inputMode={m === "completion_rate" ? "decimal" : "numeric"}
                autoComplete="off"
                defaultValue={fieldValue(readings.find((r) => r.metric === m)?.reading?.value)}
                className="max-md:h-11"
                {...props(m)}
              />
              {errors[m] ? <FieldError id={`metric-${m}-error`}>{errors[m]}</FieldError> : null}
            </Field>
          ))}
        </div>
        <FieldDescription>
          Kosongkan kolom yang angkanya belum diketahui: Studio mencatatnya sebagai belum tersedia, bukan 0. Isi 0 hanya jika hasil ukurnya memang 0. Setiap simpan menambah catatan baru
          dan tidak mengubah catatan sebelumnya.
        </FieldDescription>
      </FieldGroup>
      {errors.form ? (
        <p role="alert" className="text-sm text-destructive">
          {errors.form}
        </p>
      ) : null}
      <div className="flex sm:justify-end">
        <Button type="submit" loading={fetcher.state !== "idle"} className="max-md:h-11 max-md:w-full">
          Simpan metrik
        </Button>
      </div>
    </fetcher.Form>
  );
}
