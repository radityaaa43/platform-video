import { useState } from "react";
import { Trash2Icon } from "lucide-react";
import { redirect, useFetcher, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { TypedConfirmDialog } from "@/design-system/components/typed-confirm-dialog";
import { Button } from "@/design-system/ui/button";
import { Spinner } from "@/design-system/ui/spinner";

type Preview = components["schemas"]["VideoVersionPurgePreview"];

const objectLabels: Record<components["schemas"]["PurgeCount"]["kind"], string> = {
  video_version: "file Video Version",
  take: "Take",
  reference_file: "file referensi SKU",
  scene_version: "versi Scene",
  voice_version: "versi Voice",
  character_image: "gambar Character",
};
const refusals: Record<number, string> = {
  403: "Hanya Agency Admin yang bisa melakukan Purge.",
  404: "Video Version ini tidak ditemukan.",
  409: "Media Video Version ini sudah di-Purge.",
  422: "Nama yang Anda ketik tidak sama dengan nama Video Version.",
};

/** What a Purge of the Video Version would delete, for the confirmation dialog. */
export async function purgePreviewLoader({ params }: LoaderFunctionArgs): Promise<{ preview?: Preview; error?: string }> {
  const { data, response } = await api.GET("/brands/{brandId}/video-versions/{videoVersionId}/purge-preview", {
    params: { path: { brandId: Number(params.brandId), videoVersionId: Number(params.videoVersionId) } },
  });
  if (response.status === 401) throw redirect("/login");
  return data ? { preview: data } : { error: refusals[response.status] ?? "Pratinjau Purge belum tersedia. Coba lagi." };
}

/** Purges the Video Version once the typed name is exact; the API checks it again. */
export async function purgeVideoVersionAction({ params, request }: ActionFunctionArgs): Promise<{ done?: true; error?: string }> {
  const form = await request.formData();
  const { response } = await api.POST("/brands/{brandId}/video-versions/{videoVersionId}/purge", {
    params: { path: { brandId: Number(params.brandId), videoVersionId: Number(params.videoVersionId) } },
    body: { name: String(form.get("name") ?? "") },
  });
  if (response.status === 401) throw redirect("/login");
  return response.ok ? { done: true } : { error: refusals[response.status] ?? "Purge belum selesai. Jalankan lagi untuk menyelesaikannya." };
}

/** The destructive "Purge" button of a Video Version, with its confirmation. Shown to an Agency Admin only. */
export function PurgeVideoVersion({ brandId, videoVersionId }: { brandId: number; videoVersionId: number }) {
  const [open, setOpen] = useState(false);
  const preview = useFetcher<typeof purgePreviewLoader>();
  const purge = useFetcher<typeof purgeVideoVersionAction>();
  const url = `/brands/${brandId}/video-versions/${videoVersionId}/purge`;
  const done = purge.state === "idle" && purge.data?.done;
  const p = preview.data?.preview;
  return (
    <>
      <Button
        variant="destructive"
        className="max-md:h-11"
        onClick={() => {
          setOpen(true);
          void preview.load(url);
        }}
      >
        <Trash2Icon data-icon="inline-start" />
        Purge
      </Button>
      <TypedConfirmDialog
        open={open && !done}
        onOpenChange={setOpen}
        title={p ? `Purge ${p.name}?` : "Purge Video Version?"}
        description={`Studio menghapus file media Video Version ini dari penyimpanan. Tindakan ini tidak bisa dibatalkan. Catatan (Cost Entry, Approval, jejak audit, metrik, Post) tetap tersimpan.`}
        name={p?.name ?? ""}
        confirmLabel="Purge"
        pending={purge.state !== "idle"}
        error={purge.data?.error ?? preview.data?.error}
        onConfirm={(name) => void purge.submit({ name }, { method: "post", action: url })}
      >
        {p ? (
          <div className="flex flex-col gap-2 text-body">
            {p.purgeState === "purge_pending" ? <p className="text-warning">Purge sebelumnya terhenti. Menjalankannya lagi menyelesaikan penghapusan.</p> : null}
            <p>Yang akan dihapus:</p>
            <ul className="list-disc pl-5">
              {p.objects.map((o) => (
                <li key={o.kind}>{`${o.count} ${objectLabels[o.kind]}`}</li>
              ))}
            </ul>
            <p className="text-meta text-muted-foreground">
              Take dan aset Brand (referensi SKU, Character, Voice) tidak ikut dihapus.
              {p.unsentIntents > 0 ? ` ${p.unsentIntents} jadwal publikasi yang belum terkirim ditahan dengan Publication Hold.` : ""}
            </p>
          </div>
        ) : preview.state !== "idle" || !preview.data ? (
          <p role="status" className="flex items-center gap-2 text-meta text-muted-foreground">
            <Spinner aria-hidden="true" />
            Memeriksa isi Purge
          </p>
        ) : null}
      </TypedConfirmDialog>
    </>
  );
}
