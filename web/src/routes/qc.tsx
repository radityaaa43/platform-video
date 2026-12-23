import { useEffect, useRef, useState } from "react";
import { redirect, useFetcher, useLoaderData, type ActionFunctionArgs, type FetcherWithComponents } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { AspectList } from "@/design-system/components/aspect-list";
import { DetailList } from "@/design-system/components/detail-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { ReviewActions, ReviewPane } from "@/design-system/components/review-pane";
import { SelectableList } from "@/design-system/components/selectable-list";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { Button } from "@/design-system/ui/button";
import { Field, FieldError, FieldLabel } from "@/design-system/ui/field";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { FinalQCQueue, recordFinalReview } from "@/routes/final-qc";
import { aspectsFor, outcome, reviewReferences, type Judgement, type Verdict } from "@/routes/qc-form";
import { framingLabels, roleLabels } from "@/routes/storyboard-form";

type QCTake = components["schemas"]["QCTake"];
type SaveResult = { error?: string; saved?: boolean };

export async function qcLoader() {
  const [takes, videos] = await Promise.all([api.GET("/qc/takes"), api.GET("/qc/video-versions")]);
  if (takes.response.status === 401 || videos.response.status === 401) throw redirect("/login");
  if (!takes.data) throw new Response(null, { status: takes.response.status });
  if (!videos.data) throw new Response(null, { status: videos.response.status });
  return { ...takes.data, videoVersions: videos.data.videoVersions, videosMore: videos.data.more };
}

const refusals: Record<number, string> = {
  400: "Nilai ketujuh aspek, atau tandai satu aspek yang gagal.",
  403: "Anda tidak boleh meninjau Take ini. Brand mengaktifkan Segregation of Duties dan Anda yang membuatnya.",
  404: "Take ini tidak ditemukan.",
  409: "Take ini sudah ditinjau.",
};

const unknownCreator = "Anda tidak boleh meninjau Take ini. Brand mengaktifkan Segregation of Duties, dan tidak tercatat siapa yang membuat Take ini.";

const reasonNeeded = "Isi alasan agar Editor tahu apa yang perlu diperbaiki.";

/** Posts one Take QC decision; the queue reloads without the Take. */
export async function qcAction({ request }: ActionFunctionArgs): Promise<SaveResult> {
  const form = await request.formData();
  if (form.has("videoVersionId")) return recordFinalReview(form);
  const { response, error } = await api.POST("/brands/{brandId}/takes/{takeId}/review", {
    params: { path: { brandId: Number(form.get("brandId")), takeId: Number(form.get("takeId")) } },
    body: { aspects: JSON.parse(String(form.get("aspects"))) as Record<string, Verdict>, notes: String(form.get("notes") ?? "") },
  });
  if (response.status === 401) throw redirect("/login");
  if (response.ok) return { saved: true };
  if (response.status === 403 && (error as { error?: string } | undefined)?.error === "creator_unknown") return { error: unknownCreator };
  if ((error as { error?: string } | undefined)?.error === "reason_required") return { error: reasonNeeded };
  return { error: refusals[response.status] ?? "Keputusan belum tersimpan. Coba lagi." };
}

const day = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const sourceLabels = { generated: "Dihasilkan Provider", imported: "Footage berlisensi" } as const;
/** "Shot 1, Hook · Take 2" (or "· Keyframe 2" for a still): the Shot as the Variant page names it, and which of its Takes. */
const takeTitle = (t: QCTake) => `Shot ${t.shotPosition}, ${roleLabels[t.shotRole] ?? t.shotRole} · ${t.kind === "image" ? "Keyframe" : "Take"} ${t.takeNumber}`;
const where = (t: QCTake) => `Variant ${t.variantPosition} · ${t.campaignName}`;

function ReviewForm({ take, fetcher, played }: { take: QCTake; fetcher: FetcherWithComponents<SaveResult>; played: boolean }) {
  const [judgement, setJudgement] = useState<Judgement>({});
  const [notes, setNotes] = useState("");
  const [noReason, setNoReason] = useState(false);
  const notesField = useRef<HTMLTextAreaElement>(null);
  const shown = aspectsFor(take.talking);
  const { result, missing } = outcome(judgement, take.talking);
  const reasonMissing = noReason && result === "FAIL" && !notes.trim();
  const busy = fetcher.state !== "idle";
  const verdict =
    result === "PASS"
      ? take.kind === "image"
        ? "Hasil: Lulus. Shot ini dianimasikan dari keyframe pertama yang lulus."
        : "Hasil: Lulus. Take ini bisa dipilih sebagai Selected Take."
      : result === "FAIL"
        ? "Hasil: Gagal. Satu aspek yang gagal menahan Shot ini."
        : `${missing} aspek belum dinilai.`;

  return (
    <form
      noValidate
      className="flex flex-col gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!result) return;
        if (result === "FAIL" && !notes.trim()) {
          setNoReason(true);
          notesField.current?.focus();
          return;
        }
        void fetcher.submit({ brandId: String(take.brandId), takeId: String(take.id), aspects: JSON.stringify(judgement), notes }, { method: "post" });
      }}
    >
      <AspectList aspects={shown} judgement={judgement} onChange={setJudgement} allPassBlocked={played ? undefined : "Putar Take ini dulu sebelum menandai semua aspek lulus."} />
      <Field data-invalid={reasonMissing ? true : undefined}>
        <FieldLabel htmlFor="qc-notes" required={result === "FAIL"}>{result === "FAIL" ? "Alasan gagal" : "Catatan (opsional)"}</FieldLabel>
        <Textarea
          id="qc-notes"
          ref={notesField}
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
          maxLength={1000}
          rows={2}
          aria-required={result === "FAIL"}
          {...(reasonMissing ? { "aria-invalid": true, "aria-describedby": "qc-notes-error" } : {})}
        />
        {reasonMissing ? <FieldError id="qc-notes-error">{reasonNeeded}</FieldError> : null}
      </Field>
      <ReviewActions verdict={verdict} error={fetcher.data?.error}>
        <Button type="submit" loading={busy} disabled={!result} className="max-md:h-11">
          Simpan keputusan
        </Button>
      </ReviewActions>
    </form>
  );
}

/** The Take's footage with its references and aspects beside it. `played` turns true once playback starts, and the reviewer's pass-all shortcut waits for it; a keyframe still is seen at once. */
function Detail({ take, fetcher }: { take: QCTake; fetcher: FetcherWithComponents<SaveResult> }) {
  const still = take.kind === "image";
  const [played, setPlayed] = useState(still);
  const src = `/api/v1/brands/${take.brandId}/takes/${take.id}/stream`;
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h3 className="text-lg font-semibold">{takeTitle(take)}</h3>
        <p className="text-meta text-muted-foreground">
          {take.brandName}, {take.clientName} · {where(take)}
        </p>
      </div>
      <ReviewPane
        references={reviewReferences(take.references)}
        media={
          still ? (
            <AspectRatio ratio={9 / 16} className="w-full overflow-hidden rounded-container bg-muted">
              <img src={src} alt={takeTitle(take)} className="absolute inset-0 size-full object-contain" />
            </AspectRatio>
          ) : (
            <VideoPlayer label={takeTitle(take)} src={src} poster={take.posterUrl} onPlay={() => setPlayed(true)} />
          )
        }
        facts={
          <DetailList
            items={[
              { label: "Pesan inti", value: take.coreMessage },
              { label: "Aksi", value: take.action || "Tidak ada" },
              { label: "Dialog", value: take.dialogue || "Tidak ada" },
              { label: "Framing", value: framingLabels[take.framing] },
              { label: "Durasi target", value: `${take.durationSeconds} detik` },
              { label: "Sumber Take", value: still ? sourceLabels[take.source] : `${sourceLabels[take.source]}, ${(take.durationMs / 1000).toFixed(1)} detik` },
            ]}
          />
        }
      >
        {take.canReview ? (
          <ReviewForm key={take.id} take={take} fetcher={fetcher} played={played} />
        ) : (
          <Alert role="status">
            <AlertTitle>Take ini tidak bisa Anda tinjau</AlertTitle>
            <AlertDescription>Brand mengaktifkan Segregation of Duties, dan Anda yang membuat Take ini atau tidak tercatat siapa yang membuatnya.</AlertDescription>
          </Alert>
        )}
      </ReviewPane>
    </div>
  );
}

/** The QC queue: the video Takes and keyframe stills of the Brands where the person is a QC Reviewer, and the one chosen beside it; below it the Video Versions waiting for Final Video QC. */
export function QCPage() {
  const { takes, more, videoVersions, videosMore } = useLoaderData<typeof qcLoader>();
  const severalBrands = new Set(takes.map((t) => t.brandId)).size > 1;
  const fetcher = useFetcher<SaveResult>();
  const queue = useRef<HTMLDivElement>(null);
  const detail = useRef<HTMLDivElement>(null);
  const [chosen, setChosen] = useState<{ id?: number; position: number }>({ position: 0 });
  const current = takes.find((t) => t.id === chosen.id) ?? takes[Math.min(chosen.position, takes.length - 1)];

  // After a save the queue has moved on: say so, and put the focus back on the list so the next Take is one key away.
  const saved = fetcher.state === "idle" && fetcher.data?.saved;
  useEffect(() => {
    if (!saved) return;
    toast("Keputusan QC tersimpan");
    queue.current?.querySelector<HTMLElement>('[role="option"][tabindex="0"]')?.focus();
  }, [saved, fetcher.data]);

  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Antrean QC" description="Tinjau Take video, keyframe, dan Video Version dari Brand tempat Anda menjadi QC Reviewer. Satu aspek yang gagal menahan Shot atau video." />
      {takes.length === 0 && videoVersions.length === 0 ? (
        <EmptyState
          title="Tidak ada Take yang menunggu"
          description="Take video, keyframe, dan Video Version baru yang siap ditinjau dari Brand tempat Anda menjadi QC Reviewer muncul di sini."
        />
      ) : null}
      {current ? (
        <div className="grid gap-8 lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)]">
          <Section title="Menunggu QC" action={<StatusBadge tone="waiting">{takes.length} Take</StatusBadge>}>
            <div ref={queue}>
              <SelectableList
                label="Antrean QC"
                items={takes.map((t) => ({
                  id: t.id,
                  title: takeTitle(t),
                  meta: severalBrands ? `${t.brandName} · ${where(t)}` : where(t),
                  trailing: day.format(new Date(t.createdAt)),
                }))}
                selectedId={current.id}
                onSelect={(id) => setChosen({ id, position: takes.findIndex((t) => t.id === id) })}
                onOpen={() => detail.current?.querySelector<HTMLElement>('[data-slot="toggle-group-item"]')?.focus()}
                hint="Tekan j atau panah bawah untuk Take berikutnya, k atau panah atas untuk sebelumnya, Enter untuk mulai meninjau."
              />
              {more ? <p className="px-1 pt-2 text-meta text-muted-foreground">Menampilkan 100 Take terlama. Selesaikan ini untuk melihat berikutnya.</p> : null}
            </div>
          </Section>
          <Section title="Tinjauan">
            <div ref={detail}>
              <Detail key={current.id} take={current} fetcher={fetcher} />
            </div>
          </Section>
        </div>
      ) : null}
      <FinalQCQueue items={videoVersions} more={videosMore} />
    </div>
  );
}
