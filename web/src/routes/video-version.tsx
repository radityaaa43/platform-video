import { DownloadIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useRevalidator } from "react-router";

import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { buttonVariants } from "@/design-system/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/design-system/ui/toggle-group";
import { cn } from "@/lib/utils";
import { roleLabels } from "@/routes/storyboard-form";

type Video = components["schemas"]["StoryboardVideo"];
type Production = components["schemas"]["StoryboardProduction"];

const POLL_MS = 2000;
const audioLabels = { audio_take: "Audio terkunci", take: "Suara dari Take", silence: "Tanpa suara" } as const;
const seconds = new Intl.NumberFormat("id-ID", { minimumFractionDigits: 1, maximumFractionDigits: 1 });
const when = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const clock = (ms: number) => `${Math.floor(ms / 60000)}:${String(Math.floor(ms / 1000) % 60).padStart(2, "0")}`;

/**
 * The Video Versions auto-assembled from a locked version's Selected Takes: a player, what the video is made of, and its
 * download. Every change of a Selected Take makes a new version; the earlier ones stay and can be picked and played.
 */
export function VideoVersionSection({ brandId, video, production }: { brandId: number; video: Video; production?: Production }) {
  const { revalidate, state } = useRevalidator();
  useEffect(() => {
    if (!video.assembling) return;
    const timer = setInterval(() => {
      if (state === "idle") void revalidate();
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [video.assembling, revalidate, state]);

  const [picked, setPicked] = useState<number | null>(null);
  const current = video.versions.find((v) => v.id === picked) ?? video.versions[0];
  const base = current ? `/api/v1/brands/${brandId}/video-versions/${current.id}` : "";
  const take = (shotId: number, takeId: number) => production?.takes.filter((t) => t.shotId === shotId && t.kind === "video").findIndex((t) => t.id === takeId) ?? -1;
  const latest = video.versions[0];

  return (
    <Section
      title="Video Version"
      action={
        video.assembling ? (
          <StatusBadge tone="info">Merakit video</StatusBadge>
        ) : current ? (
          <StatusBadge tone={current.id === latest?.id ? "pass" : "neutral"}>{current.id === latest?.id ? `Versi ${current.version}, terbaru` : `Versi ${current.version}, lama`}</StatusBadge>
        ) : null
      }
    >
      <div className="grid gap-5 md:grid-cols-[13rem_minmax(0,1fr)]">
        <VideoPlayer
          label={current ? `Video Version ${current.version}` : "Video Version"}
          src={current ? `${base}/stream` : undefined}
          captions={current ? `${base}/subtitles` : undefined}
          busy={video.assembling}
          placeholder={video.assembling ? "Merakit video..." : "Belum ada Video Version."}
          className="max-md:max-w-52"
        />
        <div className="flex min-w-0 flex-col gap-4">
          {current ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-3">
                {video.versions.length > 1 ? (
                  <ToggleGroup aria-label="Versi video" value={[String(current.id)]} onValueChange={(v) => setPicked(v[0] ? Number(v[0]) : null)} variant="outline" size="sm">
                    {video.versions.map((v) => (
                      <ToggleGroupItem key={v.id} value={String(v.id)} aria-label={`Versi ${v.version}`}>
                        V{v.version}
                      </ToggleGroupItem>
                    ))}
                  </ToggleGroup>
                ) : (
                  <span />
                )}
                <a href={`${base}/download`} download className={cn(buttonVariants({ variant: "outline" }), "max-md:h-11")}>
                  <DownloadIcon aria-hidden="true" />
                  Unduh MP4
                </a>
              </div>
              <DetailList
                items={[
                  { label: "Format", value: `${current.manifest.format.width}×${current.manifest.format.height}, ${current.manifest.format.fps} fps, MP4 H.264` },
                  { label: "Durasi", value: `${clock(current.durationMs)} (${seconds.format(current.durationMs / 1000)} detik)` },
                  { label: "Subtitel", value: `${current.manifest.subtitles.cues} baris, WebVTT, tertanam dan terpisah` },
                  { label: "AI Disclosure", value: "Penanda tertanam di metadata video" },
                  { label: "Ukuran", value: `${(current.sizeBytes / 1_000_000).toFixed(1)} MB, dibuat ${when.format(new Date(current.createdAt))}` },
                  { label: "Checksum SHA-256", value: <span className="font-mono text-meta" title={current.checksum}>{current.checksum.slice(0, 16)}…</span> },
                ]}
              />
              <DataList>
                {current.manifest.shots.map((s) => {
                  const n = take(s.shotId, s.selectedTakeId) + 1;
                  return (
                    <DataListRow
                      key={s.shotId}
                      title={`Shot ${s.position}, ${roleLabels[s.role] ?? s.role}`}
                      meta={`${n > 0 ? `Take ${n}` : `Take #${s.selectedTakeId}`}, ${audioLabels[s.audio.source]}`}
                      trailing={<span className="tabular-nums">{`${seconds.format(s.actualDurationMs / 1000)} detik (target ${s.targetDurationMs / 1000})`}</span>}
                    />
                  );
                })}
              </DataList>
            </>
          ) : (
            <p className="text-meta text-muted-foreground">
              Video Version dirakit otomatis begitu setiap Shot punya Selected Take. Setiap pergantian Selected Take membuat versi baru, dan versi lama tetap ada.
            </p>
          )}
        </div>
      </div>
    </Section>
  );
}
