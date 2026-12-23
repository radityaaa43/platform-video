import { useEffect, useRef, useState } from "react";
import { redirect, useFetcher, type FetcherWithComponents } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { AspectList } from "@/design-system/components/aspect-list";
import { DetailList } from "@/design-system/components/detail-list";
import { ReviewActions, ReviewPane } from "@/design-system/components/review-pane";
import { SelectableList } from "@/design-system/components/selectable-list";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Field, FieldLabel } from "@/design-system/ui/field";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { finalAspects, finalOutcome, type FinalJudgement } from "@/routes/final-qc-form";
import { reviewReferences, type Verdict } from "@/routes/qc-form";

type QCVideoVersion = components["schemas"]["QCVideoVersion"];
type SaveResult = { error?: string; saved?: boolean };

const refusals: Record<number, string> = {
  400: "Nilai ketujuh aspek, atau tandai satu aspek yang gagal.",
  403: "Anda tidak boleh meninjau video ini. Brand mengaktifkan Segregation of Duties dan Anda yang mengunggahnya.",
  404: "Video Version ini tidak ditemukan.",
  409: "Video Version ini sudah ditinjau.",
};

/** Posts one Final Video QC decision (the QC page's action hands the form over when it names a Video Version); the queue reloads without it. */
export async function recordFinalReview(form: FormData): Promise<SaveResult> {
  const { response } = await api.POST("/brands/{brandId}/video-versions/{videoVersionId}/review", {
    params: { path: { brandId: Number(form.get("brandId")), videoVersionId: Number(form.get("videoVersionId")) } },
    body: { aspects: JSON.parse(String(form.get("aspects"))) as Record<string, Verdict>, notes: String(form.get("notes") ?? "") },
  });
  if (response.status === 401) throw redirect("/login");
  return response.ok ? { saved: true } : { error: refusals[response.status] ?? "Keputusan belum tersimpan. Coba lagi." };
}

const day = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const seconds = new Intl.NumberFormat("id-ID", { minimumFractionDigits: 1, maximumFractionDigits: 1 });
const title = (v: QCVideoVersion) => `Variant ${v.variantPosition}, Video Version ${v.version}`;
const originLabel = (v: QCVideoVersion) => (v.origin === "external" ? "External Finish" : "Dirakit otomatis");

function ReviewForm({ video, fetcher, played }: { video: QCVideoVersion; fetcher: FetcherWithComponents<SaveResult>; played: boolean }) {
  const [judgement, setJudgement] = useState<FinalJudgement>({});
  const [notes, setNotes] = useState("");
  const { result, missing } = finalOutcome(judgement);
  const verdict =
    result === "PASS"
      ? "Hasil: Lulus. Video Version ini bisa dikemas."
      : result === "FAIL"
        ? "Hasil: Gagal. Satu aspek yang gagal membuat Video Version ini tidak bisa dikemas."
        : `${missing} aspek belum dinilai.`;
  return (
    <form
      className="flex flex-col gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!result) return;
        void fetcher.submit({ brandId: String(video.brandId), videoVersionId: String(video.id), aspects: JSON.stringify(judgement), notes }, { method: "post", action: "/qc" });
      }}
    >
      <AspectList aspects={finalAspects} judgement={judgement} onChange={setJudgement} allPassBlocked={played ? undefined : "Putar video ini dulu sebelum menandai semua aspek lulus."} />
      <Field>
        <FieldLabel htmlFor="final-qc-notes">Catatan (opsional)</FieldLabel>
        <Textarea id="final-qc-notes" value={notes} onChange={(e) => setNotes(e.target.value)} maxLength={1000} rows={2} />
      </Field>
      <ReviewActions verdict={verdict} error={fetcher.data?.error}>
        <Button type="submit" loading={fetcher.state !== "idle"} disabled={!result} className="max-md:h-11">
          Simpan keputusan
        </Button>
      </ReviewActions>
    </form>
  );
}

/** The video with its references and aspects beside it. As in Take QC, `played` turns true once playback starts and the pass-all shortcut waits for it. */
function Detail({ video, fetcher }: { video: QCVideoVersion; fetcher: FetcherWithComponents<SaveResult> }) {
  const base = `/api/v1/brands/${video.brandId}/video-versions/${video.id}`;
  const ext = video.external;
  const [played, setPlayed] = useState(false);
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h3 className="text-lg font-semibold">{title(video)}</h3>
        <p className="text-meta text-muted-foreground">
          {video.brandName}, {video.clientName} · {video.campaignName}
        </p>
      </div>
      <ReviewPane
        references={reviewReferences(video.references)}
        media={
          <VideoPlayer label={title(video)} src={`${base}/stream`} poster={video.posterUrl} captions={video.origin === "assembled" ? `${base}/subtitles` : undefined} onPlay={() => setPlayed(true)} />
        }
        facts={
          <>
            <DetailList
              items={[
                { label: "Pesan inti", value: video.coreMessage },
                { label: "Asal", value: originLabel(video) },
                { label: "Durasi", value: `${seconds.format(video.durationMs / 1000)} detik` },
                { label: "Ukuran", value: `${(video.sizeBytes / 1_000_000).toFixed(1)} MB, dibuat ${day.format(new Date(video.createdAt))}` },
                ...(ext
                  ? [
                      { label: "Resolusi berkas", value: `${ext.width}×${ext.height}` },
                      { label: "Aset tambahan", value: ext.assets.length ? ext.assets.map((a) => `${a.label} (${a.license})`).join("; ") : "Tidak ada" },
                      { label: "Approved Claim", value: ext.claims.length ? ext.claims.map((c) => c.text).join("; ") : "Tidak ada" },
                    ]
                  : []),
              ]}
            />
            {ext ? (
              <Alert role="note">
                <AlertTitle>Periksa berkasnya, bukan manifes dasarnya</AlertTitle>
                <AlertDescription>External Finish tidak dianggap sama dengan manifes Storyboard Version dasarnya. Nilai video yang Anda tonton, termasuk klaim di luar yang dideklarasikan.</AlertDescription>
              </Alert>
            ) : null}
          </>
        }
      >
        {video.canReview ? (
          <ReviewForm key={video.id} video={video} fetcher={fetcher} played={played} />
        ) : (
          <Alert role="status">
            <AlertTitle>Video ini tidak bisa Anda tinjau</AlertTitle>
            <AlertDescription>Brand mengaktifkan Segregation of Duties, dan Anda yang mengunggah External Finish ini.</AlertDescription>
          </Alert>
        )}
      </ReviewPane>
    </div>
  );
}

/** The Video Versions waiting for Final Video QC, listed under the Take queue, and the one chosen beside it. Renders nothing when none wait. */
export function FinalQCQueue({ items, more }: { items: QCVideoVersion[]; more: boolean }) {
  const fetcher = useFetcher<SaveResult>();
  const queue = useRef<HTMLDivElement>(null);
  const detail = useRef<HTMLDivElement>(null);
  const [chosen, setChosen] = useState<{ id?: number; position: number }>({ position: 0 });
  const current = items.find((v) => v.id === chosen.id) ?? items[Math.min(chosen.position, items.length - 1)];
  const severalBrands = new Set(items.map((v) => v.brandId)).size > 1;

  const saved = fetcher.state === "idle" && fetcher.data?.saved;
  useEffect(() => {
    if (!saved) return;
    toast("Keputusan Final QC tersimpan");
    queue.current?.querySelector<HTMLElement>('[role="option"][tabindex="0"]')?.focus();
  }, [saved, fetcher.data]);

  if (!current) return null;
  return (
    <div className="grid gap-8 lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)]">
      <Section title="Menunggu Final QC" action={<StatusBadge tone="waiting">{items.length} video</StatusBadge>}>
        <div ref={queue}>
          <SelectableList
            label="Antrean Final Video QC"
            items={items.map((v) => ({
              id: v.id,
              title: title(v),
              meta: `${severalBrands ? `${v.brandName} · ` : ""}${v.campaignName} · ${originLabel(v)}`,
              trailing: day.format(new Date(v.createdAt)),
            }))}
            selectedId={current.id}
            onSelect={(id) => setChosen({ id, position: items.findIndex((v) => v.id === id) })}
            onOpen={() => detail.current?.querySelector<HTMLElement>('[data-slot="toggle-group-item"]')?.focus()}
            hint="Tekan j atau panah bawah untuk video berikutnya, k atau panah atas untuk sebelumnya, Enter untuk mulai meninjau."
          />
          {more ? <p className="px-1 pt-2 text-meta text-muted-foreground">Menampilkan 100 video terlama. Selesaikan ini untuk melihat berikutnya.</p> : null}
        </div>
      </Section>
      <Section title="Tinjauan Final Video QC">
        <div ref={detail}>
          <Detail key={current.id} video={current} fetcher={fetcher} />
        </div>
      </Section>
    </div>
  );
}
