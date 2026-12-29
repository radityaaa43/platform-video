import { useState } from "react";
import { Trash2Icon } from "lucide-react";
import { redirect, useFetcher, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { StatusBadge } from "@/design-system/components/status-badge";
import { TypedConfirmDialog } from "@/design-system/components/typed-confirm-dialog";
import { Button } from "@/design-system/ui/button";
import { Spinner } from "@/design-system/ui/spinner";
import { dateTime } from "@/lib/format";
import { channelLabel } from "./publication-form";

type Preview = components["schemas"]["VideoVersionPurgePreview"];

const objectLabels: Record<components["schemas"]["PurgeCount"]["kind"], string> = {
  video_version: "file Video Version",
  take: "Take",
  reference_file: "file referensi SKU",
  scene_version: "versi Scene",
  voice_version: "versi Voice",
  character_image: "gambar Character",
  character_check: "berkas bukti Gate check",
  character_study: "gambar uji Character",
  music_track: "musik Brand Kit",
};
/** Why the API refused, in words for the Agency Admin; `noun` is "Video Version" or "Brand". */
const refusals = (noun: string): Record<number, string> => ({
  403: "Hanya Agency Admin yang bisa menghapus permanen.",
  404: `${noun} ini tidak ditemukan.`,
  409: `Media ${noun} ini sudah dihapus permanen.`,
  422: `Nama yang Anda ketik tidak sama dengan nama ${noun}.`,
});
const videoVersionRefusals = refusals("Video Version");
const brandRefusals = refusals("Brand");

const takedownRefusals: Record<number, string> = {
  403: "Hanya Agency Admin yang bisa meminta posting diturunkan dari sini.",
  404: "Post ini tidak ditemukan.",
  409: "Post ini sudah diminta diturunkan atau sudah tidak tayang.",
};
/** What a Purge of the Video Version would delete, for the confirmation dialog. */
export async function purgePreviewLoader({ params }: LoaderFunctionArgs): Promise<{ preview?: Preview; error?: string }> {
  const { data, response } = await api.GET("/brands/{brandId}/video-versions/{videoVersionId}/purge-preview", {
    params: { path: { brandId: Number(params.brandId), videoVersionId: Number(params.videoVersionId) } },
  });
  if (response.status === 401) throw redirect("/login");
  return data ? { preview: data } : { error: videoVersionRefusals[response.status] ?? "Daftar media yang akan dihapus belum tersedia. Coba lagi." };
}

/** What a Purge of the whole Brand would delete, for the confirmation dialog. */
export async function purgeBrandPreviewLoader({ params }: LoaderFunctionArgs): Promise<{ preview?: Preview; error?: string }> {
  const { data, response } = await api.GET("/brands/{brandId}/purge-preview", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  return data ? { preview: data } : { error: brandRefusals[response.status] ?? "Daftar media yang akan dihapus belum tersedia. Coba lagi." };
}

/** Purges the Video Version once the typed name is exact (the API checks it again), or, for a form with `takedown`, opens a Takedown Task for that live Post. */
export async function purgeVideoVersionAction({ params, request }: ActionFunctionArgs): Promise<{ done?: true; error?: string }> {
  const form = await request.formData();
  if (form.has("takedown")) {
    const { response } = await api.POST("/brands/{brandId}/publication-intents/{intentId}/takedown-tasks", {
      params: { path: { brandId: Number(params.brandId), intentId: Number(form.get("takedown")) } },
    });
    if (response.status === 401) throw redirect("/login");
    return response.ok ? {} : { error: takedownRefusals[response.status] ?? "Permintaan menurunkan posting belum tersimpan. Coba lagi." };
  }
  const { response } = await api.POST("/brands/{brandId}/video-versions/{videoVersionId}/purge", {
    params: { path: { brandId: Number(params.brandId), videoVersionId: Number(params.videoVersionId) } },
    body: { name: String(form.get("name") ?? "") },
  });
  if (response.status === 401) throw redirect("/login");
  return response.ok ? { done: true } : { error: videoVersionRefusals[response.status] ?? "Penghapusan permanen belum selesai. Jalankan lagi untuk menyelesaikannya." };
}

/** Purges the Brand once the typed name is exact; the API checks it again. */
export async function purgeBrandAction({ params, request }: ActionFunctionArgs): Promise<{ done?: true; error?: string }> {
  const form = await request.formData();
  const { response } = await api.POST("/brands/{brandId}/purge", { params: { path: { brandId: Number(params.brandId) } }, body: { name: String(form.get("name") ?? "") } });
  if (response.status === 401) throw redirect("/login");
  return response.ok ? { done: true } : { error: brandRefusals[response.status] ?? "Penghapusan permanen belum selesai. Jalankan lagi untuk menyelesaikannya." };
}

/** The destructive "Purge" button of a Video Version, with its confirmation. Shown to an Agency Admin only. */
export function PurgeVideoVersion({ brandId, videoVersionId, ariaLabel }: { brandId: number; videoVersionId: number; ariaLabel?: string }) {
  return (
    <PurgeControl
      url={`/brands/${brandId}/video-versions/${videoVersionId}/purge`}
      label="Hapus permanen"
      ariaLabel={ariaLabel}
      fallbackTitle="Hapus permanen Video Version?"
      description="Studio menghapus file media Video Version ini dari penyimpanan. Tindakan ini tidak bisa dibatalkan. Catatan (Cost Entry, persetujuan, jejak audit, metrik, Post) tetap tersimpan."
      kept="Take dan aset Brand (referensi SKU, Character, Voice) tidak ikut dihapus."
    />
  );
}

/** The destructive "Purge Brand" button on the Brand settings page, with its confirmation. Shown to an Agency Admin only. */
export function PurgeBrand({ brandId, ariaLabel }: { brandId: number; ariaLabel?: string }) {
  return (
    <PurgeControl
      url={`/brands/${brandId}/purge`}
      label="Hapus permanen Brand"
      ariaLabel={ariaLabel}
      fallbackTitle="Hapus permanen Brand?"
      description="Studio menghapus semua file media Brand ini dari penyimpanan: Video Version, Take, dan aset milik Brand. Tindakan ini tidak bisa dibatalkan. Catatan (Cost Entry, persetujuan, jejak audit, metrik, Post) tetap tersimpan."
      kept="Character dan Voice milik Agency tidak ikut dihapus."
    />
  );
}

function PurgeControl({ url, label, ariaLabel, fallbackTitle, description, kept }: { url: string; label: string; ariaLabel?: string; fallbackTitle: string; description: string; kept: string }) {
  const [open, setOpen] = useState(false);
  const preview = useFetcher<typeof purgePreviewLoader>();
  const purge = useFetcher<typeof purgeVideoVersionAction>();
  const takedown = useFetcher<typeof purgeVideoVersionAction>();
  const done = purge.state === "idle" && purge.data?.done;
  const p = preview.data?.preview;
  return (
    <>
      <Button
        variant="destructive"
        className="max-md:h-11"
        aria-label={ariaLabel}
        onClick={() => {
          setOpen(true);
          void preview.load(url);
        }}
      >
        <Trash2Icon data-icon="inline-start" />
        {label}
      </Button>
      {done ? (
        <p role="status" className="mt-2 text-meta text-muted-foreground">
          Media sudah dihapus permanen.
        </p>
      ) : null}
      <TypedConfirmDialog
        open={open && !done}
        onOpenChange={setOpen}
        title={p ? `Hapus permanen ${p.name}?` : fallbackTitle}
        description={description}
        name={p?.name ?? ""}
        confirmLabel="Hapus permanen"
        pending={purge.state !== "idle"}
        error={purge.data?.error ?? takedown.data?.error ?? preview.data?.error}
        onConfirm={(name) => void purge.submit({ name }, { method: "post", action: url })}
      >
        {p ? (
          <div className="flex flex-col gap-2 text-body">
            {p.purgeState === "purge_pending" ? <p className="text-warning">Penghapusan permanen sebelumnya terhenti. Jalankan lagi untuk menyelesaikannya.</p> : null}
            <p>Yang akan dihapus:</p>
            <ul className="list-disc pl-5">
              {p.objects.map((o) => (
                <li key={o.kind}>{`${o.count} ${objectLabels[o.kind]}`}</li>
              ))}
            </ul>
            <p className="text-meta text-muted-foreground">
              {kept}
              {p.unsentIntents > 0 ? ` ${p.unsentIntents} jadwal publikasi yang belum terkirim akan ditahan.` : ""}
            </p>
            {p.livePosts.length > 0 ? (
              <section aria-labelledby="live-posts" className="flex flex-col gap-2">
                <h3 id="live-posts" className="text-section">
                  Post yang masih tayang
                </h3>
                <p className="text-meta text-muted-foreground">
                  Penghapusan permanen tidak menurunkan Post. Minta Publisher menurunkannya bila Post itu tidak boleh tayang lagi.
                </p>
                <DataList>
                  {p.livePosts.map((post) => (
                    <DataListRow
                      key={post.intentId}
                      title={`${channelLabel[post.channel] ?? post.channel} @${post.handle}`}
                      meta={`Tayang ${dateTime(post.publishedAt)}`}
                      trailing={
                        post.takedownTask ? (
                          <StatusBadge tone={post.takedownTask.status === "done" ? "pass" : "waiting"}>
                            {post.takedownTask.status === "done" ? "Posting sudah diturunkan" : "Posting harus diturunkan"}
                          </StatusBadge>
                        ) : (
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="max-md:h-11"
                            disabled={takedown.state !== "idle"}
                            onClick={() => void takedown.submit({ takedown: String(post.intentId) }, { method: "post", action: url })}
                          >
                            {takedown.state !== "idle" && takedown.formData?.get("takedown") === String(post.intentId) ? <Spinner data-icon="inline-start" /> : null}
                            Minta posting diturunkan
                          </Button>
                        )
                      }
                    />
                  ))}
                </DataList>
              </section>
            ) : null}
          </div>
        ) : preview.state !== "idle" || !preview.data ? (
          <p role="status" className="flex items-center gap-2 text-meta text-muted-foreground">
            <Spinner aria-hidden="true" />
            Memeriksa media yang akan dihapus
          </p>
        ) : null}
      </TypedConfirmDialog>
    </>
  );
}
