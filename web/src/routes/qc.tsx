import { CheckCheckIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { redirect, useFetcher, useLoaderData, type ActionFunctionArgs, type FetcherWithComponents } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { SelectableList } from "@/design-system/components/selectable-list";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Field, FieldLabel } from "@/design-system/ui/field";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { ToggleGroup, ToggleGroupItem } from "@/design-system/ui/toggle-group";
import { aspectsFor, outcome, type AspectKey, type Judgement, type Verdict } from "@/routes/qc-form";
import { framingLabels, roleLabels } from "@/routes/storyboard-form";

type QCTake = components["schemas"]["QCTake"];
type SaveResult = { error?: string; saved?: boolean };

export async function qcLoader() {
  const { data, response } = await api.GET("/qc/takes");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

const refusals: Record<number, string> = {
  400: "Nilai ketujuh aspek, atau tandai satu aspek yang gagal.",
  403: "Anda tidak boleh meninjau Take ini. Brand mengaktifkan Segregation of Duties dan Anda yang membuatnya.",
  404: "Take ini tidak ditemukan.",
  409: "Take ini sudah ditinjau.",
};

const unknownCreator = "Anda tidak boleh meninjau Take ini. Brand mengaktifkan Segregation of Duties, dan tidak tercatat siapa yang membuat Take ini.";

/** Posts one Take QC decision; the queue reloads without the Take. */
export async function qcAction({ request }: ActionFunctionArgs): Promise<SaveResult> {
  const form = await request.formData();
  const { response, error } = await api.POST("/brands/{brandId}/takes/{takeId}/review", {
    params: { path: { brandId: Number(form.get("brandId")), takeId: Number(form.get("takeId")) } },
    body: { aspects: JSON.parse(String(form.get("aspects"))) as Record<string, Verdict>, notes: String(form.get("notes") ?? "") },
  });
  if (response.status === 401) throw redirect("/login");
  if (response.ok) return { saved: true };
  if (response.status === 403 && (error as { error?: string } | undefined)?.error === "creator_unknown") return { error: unknownCreator };
  return { error: refusals[response.status] ?? "Keputusan belum tersimpan. Coba lagi." };
}

const day = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const sourceLabels = { generated: "Dihasilkan Provider", imported: "Footage berlisensi" } as const;
/** "Shot 1, Hook · Take 2": the Shot as the Variant page names it, and which of its Takes. */
const takeTitle = (t: QCTake) => `Shot ${t.shotPosition}, ${roleLabels[t.shotRole] ?? t.shotRole} · Take ${t.takeNumber}`;
const where = (t: QCTake) => `Variant ${t.variantPosition} · ${t.campaignName}`;

function ReviewForm({ take, fetcher }: { take: QCTake; fetcher: FetcherWithComponents<SaveResult> }) {
  const [judgement, setJudgement] = useState<Judgement>({});
  const [notes, setNotes] = useState("");
  const shown = aspectsFor(take.talking);
  const { result, missing } = outcome(judgement, take.talking);
  const busy = fetcher.state !== "idle";
  const set = (key: AspectKey, value: Verdict | undefined) => setJudgement((j) => ({ ...j, [key]: value }));
  const verdict =
    result === "PASS"
      ? "Hasil: Lulus. Take ini bisa dipilih sebagai Selected Take."
      : result === "FAIL"
        ? "Hasil: Gagal. Satu aspek yang gagal menahan Shot ini."
        : `${missing} aspek belum dinilai.`;

  return (
    <form
      className="flex flex-col gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!result) return;
        void fetcher.submit({ brandId: String(take.brandId), takeId: String(take.id), aspects: JSON.stringify(judgement), notes }, { method: "post" });
      }}
    >
      <div className="flex flex-col gap-1">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="font-semibold">Aspek kritis</h3>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setJudgement(Object.fromEntries(shown.map((a) => [a.key, "PASS"])) as Judgement)}
          >
            <CheckCheckIcon data-icon="inline-start" />
            Semua lulus
          </Button>
        </div>
        <DataList>
          {shown.map((a) => (
            <DataListRow
              key={a.key}
              title={<span id={`aspect-${a.key}`}>{a.label}</span>}
              meta={a.hint}
              trailing={
                <ToggleGroup
                  aria-labelledby={`aspect-${a.key}`}
                  value={judgement[a.key] ? [judgement[a.key]!] : []}
                  onValueChange={(v) => set(a.key, v[0] as Verdict | undefined)}
                  className="text-foreground"
                >
                  <ToggleGroupItem value="PASS" variant="pass" className="max-md:h-11" aria-label={`${a.label}: lulus`}>
                    Lulus
                  </ToggleGroupItem>
                  <ToggleGroupItem value="FAIL" variant="fail" className="max-md:h-11" aria-label={`${a.label}: gagal`}>
                    Gagal
                  </ToggleGroupItem>
                </ToggleGroup>
              }
            />
          ))}
        </DataList>
      </div>
      <Field>
        <FieldLabel htmlFor="qc-notes">Catatan (opsional)</FieldLabel>
        <Textarea id="qc-notes" value={notes} onChange={(e) => setNotes(e.target.value)} maxLength={1000} rows={2} />
      </Field>
      {fetcher.data?.error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{fetcher.data.error}</AlertDescription>
        </Alert>
      ) : null}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p role="status" className="text-sm">
          {verdict}
        </p>
        <Button type="submit" loading={busy} disabled={!result} className="max-md:h-11">
          Simpan keputusan
        </Button>
      </div>
    </form>
  );
}

function Detail({ take, fetcher }: { take: QCTake; fetcher: FetcherWithComponents<SaveResult> }) {
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h3 className="text-lg font-semibold">{takeTitle(take)}</h3>
        <p className="text-meta text-muted-foreground">
          {take.brandName}, {take.clientName} · {where(take)}
        </p>
      </div>
      <DetailList
        items={[
          { label: "Pesan inti", value: take.coreMessage },
          { label: "Aksi", value: take.action || "Tidak ada" },
          { label: "Dialog", value: take.dialogue || "Tidak ada" },
          { label: "Framing", value: framingLabels[take.framing] },
          { label: "Durasi target", value: `${take.durationSeconds} detik` },
          { label: "Sumber Take", value: `${sourceLabels[take.source]}, ${(take.durationMs / 1000).toFixed(1)} detik` },
        ]}
      />
      {take.canReview ? (
        <ReviewForm key={take.id} take={take} fetcher={fetcher} />
      ) : (
        <Alert role="status">
          <AlertTitle>Take ini tidak bisa Anda tinjau</AlertTitle>
          <AlertDescription>Brand mengaktifkan Segregation of Duties, dan Anda yang membuat Take ini atau tidak tercatat siapa yang membuatnya.</AlertDescription>
        </Alert>
      )}
    </div>
  );
}

/** The QC queue: the video Takes of the Brands where the person is a QC Reviewer, and the one chosen beside it. */
export function QCPage() {
  const { takes, more } = useLoaderData<typeof qcLoader>();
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
      <PageHeader title="Antrean QC" description="Tinjau Take video dari Brand tempat Anda menjadi QC Reviewer. Satu aspek yang gagal menahan Shot." />
      {takes.length === 0 || !current ? (
        <EmptyState
          title="Tidak ada Take yang menunggu"
          description="Take video baru dari Brand tempat Anda menjadi QC Reviewer muncul di sini setelah produksinya selesai."
        />
      ) : (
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
              <Detail take={current} fetcher={fetcher} />
            </div>
          </Section>
        </div>
      )}
    </div>
  );
}
