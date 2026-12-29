import { DownloadIcon } from "lucide-react";
import { useState } from "react";
import { Link, redirect, useFetcher, useLocation, useRouteLoaderData, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";

import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { FoldedGroup } from "@/design-system/components/folded-group";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertAction, AlertDescription } from "@/design-system/ui/alert";
import { Button, buttonVariants } from "@/design-system/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/design-system/ui/toggle-group";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/design-system/ui/tooltip";
import { fileSize, oneDecimal, seconds, shortDateTime } from "@/lib/format";
import { cn } from "@/lib/utils";
import { FinalQCPanel } from "@/routes/final-video-qc";
import { PurgeVideoVersion } from "@/routes/purge";
import type { appLoader } from "@/routes/app-layout";
import { roleLabels, type Shot } from "@/routes/storyboard-form";

type Video = components["schemas"]["StoryboardVideo"];
type Production = components["schemas"]["StoryboardProduction"];

const audioLabels = { audio_take: "Audio terkunci", take: "Suara dari Take", silence: "Tanpa suara" } as const;
const clock = (ms: number) => `${Math.floor(ms / 60000)}:${String(Math.floor(ms / 1000) % 60).padStart(2, "0")}`;

const refusals: Record<number, string> = {
  403: "Hanya Editor dan Account Manager yang bisa merakit ulang.",
  404: "Storyboard ini tidak ditemukan.",
  409: "Tidak ada perakitan yang gagal untuk diulang.",
};

/** "Rakit ulang" posts here: it queues a failed assembly again (local FFmpeg, no paid call). */
export async function retryAssemblyAction({ params }: ActionFunctionArgs): Promise<{ error?: string }> {
  const { response } = await api.POST("/brands/{brandId}/storyboard-versions/{versionId}/assembly-retries", {
    params: { path: { brandId: Number(params.brandId), versionId: Number(params.versionId) } },
  });
  if (response.status === 401) throw redirect("/login");
  return response.ok ? {} : { error: refusals[response.status] ?? "Perakitan ulang belum berjalan. Coba lagi." };
}

/** Why an assembly gave up, in words the Editor can act on. `takeName` names the Take at fault, such as "Take 2 pada Shot 1". */
export function failureText(failure: NonNullable<Video["failure"]>, takeName: string): string {
  switch (failure.code) {
    case "unreadable_take":
      return `${takeName} tidak bisa dibaca sebagai video.`;
    case "encode_failed":
      return "FFmpeg gagal menyusun video.";
    case "timeout":
      return "Perakitan melewati batas waktu.";
    default:
      return "Terjadi kesalahan yang tidak terduga.";
  }
}

/** The failed assembly, with "Rakit ulang" for an Editor or Account Manager. */
function AssemblyFailure({ versionId, brandId, failure, canRetry, takeName }: { versionId: number; brandId: number; failure: NonNullable<Video["failure"]>; canRetry: boolean; takeName: string }) {
  const fetcher = useFetcher<{ error?: string }>();
  return (
    <Alert variant="destructive">
      <AlertDescription>
        Perakitan video gagal. {failureText(failure, takeName)}
        {canRetry ? " Anda bisa mencoba lagi." : null}
        {fetcher.data?.error ? ` ${fetcher.data.error}` : null}
      </AlertDescription>
      {canRetry ? (
        <AlertAction>
          <Button variant="outline" size="sm" loading={fetcher.state !== "idle"} onClick={() => void fetcher.submit({}, { method: "post", action: `/brands/${brandId}/storyboard-versions/${versionId}/assembly-retries` })}>
            Rakit ulang
          </Button>
        </AlertAction>
      ) : null}
    </Alert>
  );
}

/** The subtitle files of a Video Version, named like its MP4: only the ones it has, none once the media is Purged. */
export function subtitleDownloads(base: string, v: Video["versions"][number]) {
  if (v.purgeState !== "available") return [];
  const file = `video-version-${v.id}`;
  return [
    ...(v.srtUrl ? [{ label: "SRT", href: v.srtUrl, file: `${file}.srt` }] : []),
    ...(v.manifest?.subtitles.cues ? [{ label: "WebVTT", href: `${base}/subtitles`, file: `${file}.vtt` }] : []), // none for an External Finish, or without dialogue (no cues)
  ];
}

/** The Shots whose speech the video waits for; a failed voice job links to its Shot, where "Buat ulang" retries it. */
function AwaitingSpeech({ awaiting }: { awaiting: Video["awaitingSpeech"] }) {
  const { search } = useLocation();
  return awaiting.map((w) =>
    w.failed ? (
      <Alert key={w.shotId} variant="destructive">
        <AlertDescription>{`Pembuatan suara Shot ${w.position} gagal, jadi perakitan video ditahan. Buat ulang Shot itu untuk membuat suaranya lagi.`}</AlertDescription>
        <AlertAction>
          <Link to={{ search, hash: `#shot-${w.shotId}` }} className={cn(buttonVariants({ variant: "outline", size: "sm" }), "max-md:h-11")}>
            {`Ke Shot ${w.position}`}
          </Link>
        </AlertAction>
      </Alert>
    ) : (
      <Alert key={w.shotId} role="status">
        <AlertDescription>{`Video menunggu suara Shot ${w.position}. ${w.unresolved ? "Status suaranya di Provider belum pasti dan perlu diperiksa operator." : "Perakitan berjalan otomatis setelah suaranya jadi."}`}</AlertDescription>
      </Alert>
    ),
  );
}

/**
 * The Video Versions auto-assembled from a locked version's Selected Takes: a player, what the video is made of, and its
 * download. Every change of a Selected Take makes a new version; the earlier ones stay and can be picked and played.
 */
export function VideoVersionSection({ brandId, versionId, video, production, shots }: { brandId: number; versionId: number; video: Video; production?: Production; shots: Shot[] }) {
  const [picked, setPicked] = useState<number | null>(null);
  const agencyRole = useRouteLoaderData<typeof appLoader>("app")?.user.agencyRole;
  const current = video.versions.find((v) => v.id === picked) ?? video.versions[0];
  const base = current ? `/api/v1/brands/${brandId}/video-versions/${current.id}` : "";
  const gone = !!current && current.purgeState !== "available"; // Purged, or a Purge that stopped half-way: there is no file to play
  const take = (shotId: number, takeId: number) => production?.takes.filter((t) => t.shotId === shotId && t.kind === "video").findIndex((t) => t.id === takeId) ?? -1;
  const latest = video.versions[0];
  const failedTake = video.failure?.takeId ? production?.takes.find((t) => t.id === video.failure?.takeId) : undefined;
  const failedShot = shots.find((s) => s.id === failedTake?.shotId);
  const failedName = failedTake && failedShot ? `Take ${take(failedTake.shotId, failedTake.id) + 1} pada Shot ${failedShot.position}` : "Salah satu Take";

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
      {/* The player column shrinks (to 13rem at least) on a short viewport so the whole 9:16 player stays on the first screen; 34rem is the chrome above it (header, Variant pills, stage strip, tabs, Section title). */}
      <div className="grid gap-5 md:grid-cols-[min(18rem,max(13rem,calc((100dvh-34rem)*9/16)))_minmax(0,1fr)]">
        <VideoPlayer
          label={current ? `Video Version ${current.version}` : "Video Version"}
          src={current && !gone ? `${base}/stream` : undefined}
          poster={current?.posterUrl}
          captions={current?.manifest && !gone ? `${base}/subtitles` : undefined}
          busy={video.assembling}
          placeholder={gone ? "Media sudah dihapus permanen." : video.assembling ? "Merakit video..." : video.failure ? "Video belum tersedia." : "Belum ada Video Version."}
        />
        <div className="flex min-w-0 flex-col gap-4">
          <AwaitingSpeech awaiting={video.awaitingSpeech} />
          {video.failure ? <AssemblyFailure versionId={versionId} brandId={brandId} failure={video.failure} canRetry={video.canRetry} takeName={failedName} /> : null}
          {current ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-3">
                {video.versions.length > 1 ? (
                  <ToggleGroup aria-label="Versi video" value={[String(current.id)]} onValueChange={(v) => setPicked(v[0] ? Number(v[0]) : null)} variant="outline" size="sm">
                    {video.versions.map((v) => (
                      <Tooltip key={v.id}>
                        <TooltipTrigger render={<ToggleGroupItem value={String(v.id)} className="max-md:h-11 max-md:min-w-11" />}>
                          Versi {v.version}
                          {v.origin === "external" ? ", External Finish" : ""}
                        </TooltipTrigger>
                        <TooltipContent>{v.origin === "external" ? "Diunggah dari video yang di-finishing di luar platform." : "Dirakit otomatis dari Selected Take."}</TooltipContent>
                      </Tooltip>
                    ))}
                  </ToggleGroup>
                ) : (
                  <span />
                )}
                <div className="flex flex-wrap gap-2">
                  {gone ? null : (
                    <a href={`${base}/download`} download className={cn(buttonVariants({ variant: "outline" }), "max-md:h-11")}>
                      <DownloadIcon aria-hidden="true" />
                      Unduh MP4
                    </a>
                  )}
                  {subtitleDownloads(base, current).map((d) => (
                    <a key={d.label} href={d.href} download={d.file} className={cn(buttonVariants({ variant: "outline" }), "max-md:h-11")}>
                      <DownloadIcon aria-hidden="true" />
                      Unduh {d.label}
                    </a>
                  ))}
                  {agencyRole === "agency_admin" && current.purgeState !== "purged" ? <PurgeVideoVersion key={current.id} brandId={brandId} videoVersionId={current.id} /> : null}
                </div>
              </div>
              {gone ? (
                <div className="flex flex-wrap items-center gap-2">
                  <StatusBadge tone={current.purgeState === "purged" ? "neutral" : "waiting"}>{current.purgeState === "purged" ? "Media sudah dihapus permanen" : "Penghapusan permanen belum selesai"}</StatusBadge>
                  {current.purgedAt ? <span className="text-meta text-muted-foreground">{`${shortDateTime(current.purgedAt)}, oleh ${current.purgedBy}`}</span> : null}
                </div>
              ) : null}
              <DetailList
                items={[
                  { label: "Durasi", value: `${clock(current.durationMs)} (${oneDecimal(current.durationMs / 1000)} detik)` },
                  { label: "Dibuat", value: shortDateTime(current.createdAt) },
                ]}
              />
              <FinalQCPanel brandId={brandId} versionId={versionId} current={current} canFinish={video.canFinish} />
              <FoldedGroup title="Detail teknis">
                <DetailList
                  items={[
                    ...(current.manifest ? [{ label: "Format", value: `${current.manifest.format.width}×${current.manifest.format.height}, ${current.manifest.format.fps} fps, MP4 H.264` }] : []),
                    ...(current.manifest ? [{ label: "Subtitel", value: `${current.manifest.subtitles.cues} baris, WebVTT, tertanam dan terpisah` }, { label: "AI Disclosure", value: "Penanda tertanam di metadata video" }] : []),
                    { label: "Ukuran", value: fileSize(current.sizeBytes) },
                    { label: "Checksum SHA-256", value: <span className="font-mono text-meta" title={current.checksum}>{current.checksum.slice(0, 16)}…</span> },
                  ]}
                />
              </FoldedGroup>
              <DataList>
                {(current.manifest?.shots ?? []).map((s) => {
                  const n = take(s.shotId, s.selectedTakeId) + 1;
                  return (
                    <DataListRow
                      key={s.shotId}
                      title={`Shot ${s.position}, ${roleLabels[s.role] ?? s.role}`}
                      meta={`${n > 0 ? `Take ${n}` : `Take #${s.selectedTakeId}`}, ${audioLabels[s.audio.source]}`}
                      trailing={<span className="tabular-nums">{`${oneDecimal(s.actualDurationMs / 1000)} detik (target ${seconds(s.targetDurationMs)})`}</span>}
                    />
                  );
                })}
              </DataList>
            </>
          ) : video.failure ? null : (
            <p className="text-meta text-muted-foreground">
              Video Version dirakit otomatis begitu setiap Shot punya Selected Take dan suaranya selesai. Setiap pergantian Selected Take membuat versi baru, dan versi lama tetap ada.
            </p>
          )}
          {current ? null : <FinalQCPanel brandId={brandId} versionId={versionId} current={current} canFinish={video.canFinish} />}
        </div>
      </div>
    </Section>
  );
}
