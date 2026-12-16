import { useState } from "react";
import { PlayIcon, XIcon } from "lucide-react";
import { redirect, useFetcher, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { Section } from "@/design-system/components/section";
import { StatusBadge, type Tone } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { roleLabels, type Shot } from "@/routes/storyboard-form";

type Take = components["schemas"]["ProductionTake"];
type Production = components["schemas"]["StoryboardProduction"];

const qcLabels: Record<"PASS" | "FAIL" | "", { label: string; tone: Tone }> = {
  PASS: { label: "QC lulus", tone: "pass" },
  FAIL: { label: "QC gagal", tone: "fail" },
  "": { label: "Belum ditinjau", tone: "waiting" },
};
const refusals: Record<number, string> = {
  403: "Hanya Editor dan Account Manager yang memilih Selected Take.",
  404: "Take ini tidak ditemukan.",
  409: "Hanya Take dengan QC lulus yang bisa dipilih.",
};
const sourceLabels = { generated: "Dihasilkan Provider", imported: "Footage berlisensi" } as const;
const time = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

/** Picks a Take as the Selected Take of a Shot. Only a Take with QC PASS qualifies; the API refuses every other. */
export async function selectTakeAction({ params, request }: ActionFunctionArgs): Promise<{ error?: string }> {
  const form = await request.formData();
  const { response } = await api.PUT("/brands/{brandId}/shots/{shotId}/selected-take", {
    params: { path: { brandId: Number(params.brandId), shotId: Number(params.shotId) } },
    body: { takeId: Number(form.get("takeId")) },
  });
  if (response.status === 401) throw redirect("/login");
  return response.ok ? {} : { error: refusals[response.status] ?? "Pilihan belum tersimpan. Coba lagi." };
}

function TakeRow({
  brandId,
  take,
  number,
  canManage,
  playing,
  onPlay,
}: {
  brandId: number;
  take: Take;
  number: number;
  canManage: boolean;
  playing: boolean;
  onPlay: () => void;
}) {
  const fetcher = useFetcher<{ error?: string }>();
  const qc = qcLabels[take.qc ?? ""];
  return (
    <>
      <DataListRow
        title={`Take ${number}`}
        meta={`${sourceLabels[take.source]}, ${time.format(new Date(take.createdAt))}`}
        trailing={
          <>
            <Button variant="outline" size="sm" onClick={onPlay} aria-label={`${playing ? "Tutup pemutar" : "Putar"} Take ${number}`}>
              {playing ? <XIcon data-icon="inline-start" /> : <PlayIcon data-icon="inline-start" />}
              {playing ? "Tutup" : "Putar"}
            </Button>
            {take.selected ? <StatusBadge tone="info">Selected Take</StatusBadge> : null}
            <StatusBadge tone={qc.tone}>{qc.label}</StatusBadge>
            {canManage && take.qc === "PASS" && !take.selected ? (
              <Button
                variant="outline"
                size="sm"
                loading={fetcher.state !== "idle"}
                onClick={() => void fetcher.submit({ takeId: String(take.id) }, { method: "put", action: `/brands/${brandId}/shots/${take.shotId}/selected-take` })}
                aria-label={`Pilih Take ${number} sebagai Selected Take`}
              >
                Pilih
              </Button>
            ) : null}
          </>
        }
      />
      {playing ? (
        <li className="py-3">
          <VideoPlayer label={`Take ${number}`} src={`/api/v1/brands/${brandId}/takes/${take.id}/stream`} poster={take.posterUrl} autoPlay className="max-w-52" />
        </li>
      ) : null}
      {fetcher.data?.error ? (
        <li>
          <Alert variant="destructive" role="alert">
            <AlertDescription>{fetcher.data.error}</AlertDescription>
          </Alert>
        </li>
      ) : null}
    </>
  );
}

/**
 * The video Takes of each Shot with their QC result and the Selected Take. An Editor picks the Selected Take among Takes
 * with QC PASS; a Shot shared with another Variant keeps one Selected Take, so every Variant shows the same one.
 */
export function TakeSelection({ brandId, production, shots, canManage }: { brandId: number; production: Production; shots: Shot[]; canManage: boolean }) {
  const [playing, setPlaying] = useState<number>(); // one player on the page: playing another Take moves it
  const groups = shots
    .map((shot) => ({ shot, takes: production.takes.filter((t) => t.shotId === shot.id && t.kind === "video") }))
    .filter((g) => g.takes.length > 0);
  if (groups.length === 0) return null;
  return (
    <Section title="Selected Take">
      <p className="text-meta text-muted-foreground">
        Hanya Take dengan QC lulus yang bisa dipilih. Shot yang dipakai beberapa Variant memakai Selected Take yang sama di semuanya.
      </p>
      <div className="flex flex-col gap-5">
        {groups.map(({ shot, takes }) => (
          <div key={shot.id} className="flex flex-col gap-1">
            <h3 className="font-semibold">{`Shot ${shot.position}, ${roleLabels[shot.role]}`}</h3>
            <DataList>
              {takes.map((t, i) => (
                <TakeRow key={t.id} brandId={brandId} take={t} number={i + 1} canManage={canManage} playing={playing === t.id} onPlay={() => setPlaying(playing === t.id ? undefined : t.id)} />
              ))}
            </DataList>
          </div>
        ))}
      </div>
    </Section>
  );
}
