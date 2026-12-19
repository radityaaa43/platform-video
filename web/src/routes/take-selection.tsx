import { useEffect, useRef, useState } from "react";
import { ColumnsIcon, PlayIcon, XIcon } from "lucide-react";
import { redirect, useFetcher, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { MediaGrid, MediaTile } from "@/design-system/components/media-tile";
import { Section } from "@/design-system/components/section";
import { StatusBadge, type Tone } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Toggle } from "@/design-system/ui/toggle";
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

function TakeTile({
  brandId,
  take,
  number,
  canManage,
  playing,
  comparing,
  onPlay,
  onCompare,
}: {
  brandId: number;
  take: Take;
  number: number;
  canManage: boolean;
  playing: boolean;
  comparing: boolean;
  onPlay: () => void;
  onCompare: (on: boolean) => void;
}) {
  const fetcher = useFetcher<{ error?: string }>();
  const qc = qcLabels[take.qc ?? ""];
  const label = `Take ${number}`;
  const available = take.purgeState === "available"; // a Purged Take has no file to play or compare
  const compareToggle = useRef<HTMLButtonElement>(null);
  // Pilih disappears once the Take is selected: keep the keyboard focus on the tile, but only when it was lost with the
  // button. A person who has moved on (pressing a tab, say) keeps their focus; stealing it scrolls the panel under their pointer.
  useEffect(() => {
    if (take.selected && fetcher.data && document.activeElement === document.body) compareToggle.current?.focus();
  }, [take.selected, fetcher.data]);
  return (
    <MediaTile
      label={label}
      poster={take.posterUrl}
      onPlay={onPlay}
      playable={available}
      selected={take.selected}
      player={playing ? <VideoPlayer label={label} src={`/api/v1/brands/${brandId}/takes/${take.id}/stream`} poster={take.posterUrl} autoPlay /> : undefined}
      meta={`${sourceLabels[take.source]}, ${time.format(new Date(take.createdAt))}`}
      badges={
        <>
          {take.selected ? <StatusBadge tone="info">Selected Take</StatusBadge> : null}
          <StatusBadge tone={qc.tone}>{qc.label}</StatusBadge>
          {available ? null : <StatusBadge tone="neutral">Media sudah di-Purge</StatusBadge>}
        </>
      }
      actions={
        <>
          {canManage && available && take.qc === "PASS" && !take.selected ? (
            <Button
              variant="outline"
              size="sm"
              className="max-md:h-11"
              loading={fetcher.state !== "idle"}
              onClick={() => void fetcher.submit({ takeId: String(take.id) }, { method: "put", action: `/brands/${brandId}/shots/${take.shotId}/selected-take` })}
              aria-label={`Pilih ${label} sebagai Selected Take`}
            >
              Pilih
            </Button>
          ) : null}
          {available ? (
            <Toggle ref={compareToggle} variant="outline" size="sm" className="max-md:h-11" pressed={comparing} onPressedChange={onCompare} aria-label={`Bandingkan ${label}`}>
              <ColumnsIcon data-icon="inline-start" />
              Bandingkan
            </Toggle>
          ) : null}
          {playing ? (
            <Button variant="outline" size="sm" className="max-md:h-11" onClick={onPlay} aria-label={`Tutup pemutar ${label}`}>
              <XIcon data-icon="inline-start" />
              Tutup
            </Button>
          ) : null}
          {fetcher.data?.error ? (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{fetcher.data.error}</AlertDescription>
            </Alert>
          ) : null}
        </>
      }
    />
  );
}

/** The Takes of one Shot as tiles. Up to two can be marked for comparison: they then play side by side, started together. */
function ShotTakes({
  brandId,
  shot,
  takes,
  canManage,
  playing,
  setPlaying,
}: {
  brandId: number;
  shot: Shot;
  takes: Take[];
  canManage: boolean;
  playing?: number;
  setPlaying: (id?: number) => void;
}) {
  const [compare, setCompare] = useState<number[]>([]); // oldest first: marking a third drops the oldest
  const panel = useRef<HTMLDivElement>(null);
  const number = (t: Take) => takes.indexOf(t) + 1;
  const pair = compare.length === 2 ? compare.map((id) => takes.find((t) => t.id === id)!) : [];
  return (
    <div className="flex flex-col gap-3">
      <h3 className="font-semibold">{`Shot ${shot.position}, ${roleLabels[shot.role]}`}</h3>
      {pair.length === 2 ? (
        <div ref={panel} role="group" aria-label={`Perbandingan Shot ${shot.position}`} className="grid grid-cols-2 gap-3 rounded-container border bg-card p-3 sm:max-w-md">
          {pair.map((t) => (
            <div key={t.id} className="flex flex-col gap-2">
              <span className="text-section">{`Take ${number(t)}`}</span>
              <VideoPlayer label={`Perbandingan Take ${number(t)}`} src={`/api/v1/brands/${brandId}/takes/${t.id}/stream`} poster={t.posterUrl} />
            </div>
          ))}
          <Button
            variant="outline"
            size="sm"
            className="col-span-2 max-md:h-11"
            onClick={() => panel.current?.querySelectorAll("video").forEach((v) => { v.currentTime = 0; void v.play(); })}
          >
            <PlayIcon data-icon="inline-start" />
            Putar bersama
          </Button>
        </div>
      ) : null}
      <MediaGrid>
        {takes.map((t) => (
          <TakeTile
            key={t.id}
            brandId={brandId}
            take={t}
            number={number(t)}
            canManage={canManage}
            playing={playing === t.id}
            comparing={compare.includes(t.id)}
            onPlay={() => setPlaying(playing === t.id ? undefined : t.id)}
            onCompare={(on) => setCompare((c) => (on ? [...c, t.id].slice(-2) : c.filter((id) => id !== t.id)))}
          />
        ))}
      </MediaGrid>
    </div>
  );
}

/**
 * The video Takes of each Shot as tiles with their poster, QC result and the Selected Take. An Editor picks the Selected Take
 * among Takes with QC PASS; a Shot shared with another Variant keeps one Selected Take, so every Variant shows the same one.
 */
export function TakeSelection({ brandId, production, shots, canManage }: { brandId: number; production: Production; shots: Shot[]; canManage: boolean }) {
  const [playing, setPlaying] = useState<number>(); // one player in a tile: playing another Take moves it
  const groups = shots
    .map((shot) => ({ shot, takes: production.takes.filter((t) => t.shotId === shot.id && t.kind === "video") }))
    .filter((g) => g.takes.length > 0);
  if (groups.length === 0) return null;
  return (
    <Section title="Selected Take">
      <p className="text-meta text-muted-foreground">
        Hanya Take dengan QC lulus yang bisa dipilih. Tandai dua Take dengan Bandingkan untuk memutarnya berdampingan. Shot yang dipakai beberapa Variant memakai Selected Take yang sama di semuanya.
      </p>
      <div className="flex flex-col gap-6">
        {groups.map(({ shot, takes }) => (
          <ShotTakes key={shot.id} brandId={brandId} shot={shot} takes={takes} canManage={canManage} playing={playing} setPlaying={setPlaying} />
        ))}
      </div>
    </Section>
  );
}
