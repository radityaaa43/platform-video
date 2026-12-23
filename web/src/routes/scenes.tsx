import { HistoryIcon, ImagePlusIcon, PlusIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { EntityGrid } from "@/design-system/components/entity-card";
import { PageHeader } from "@/design-system/components/page-header";
import { PurgedMedia } from "@/design-system/components/purged-media";
import { StatusBadge } from "@/design-system/components/status-badge";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { Button } from "@/design-system/ui/button";
import { Card, CardAction, CardDescription, CardFooter, CardHeader, CardTitle } from "@/design-system/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { errorMessage } from "@/messages";
import { readName } from "@/routes/name-dialog";
import { SceneDialog, type SceneResult } from "@/routes/scene-dialog";

const maxBytes = 50 * 1024 * 1024; // the server's limit; it checks again

// Scene images are never video, so two of the shared upload messages need their own wording.
const sceneMessages: Record<string, string> = {
  no_file: "Pilih gambar Scene terlebih dahulu.",
  unsupported_type: "Jenis berkas tidak didukung. Scene hanya menerima gambar PNG atau JPEG.",
};
const invalidName = "Isi nama Scene, paling banyak 100 karakter.";

const fileFailure = (code: string): SceneResult => ({ error: sceneMessages[code] ?? errorMessage(code), field: "file" });

export async function scenesLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/scenes", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The form's `intent` says which request this is: create a Scene, or replace the image of the Scene in `sceneId`. */
export async function scenesAction({ params, request }: ActionFunctionArgs): Promise<SceneResult> {
  const form = await request.formData();
  const file = form.get("file");
  const brandId = Number(params.brandId);
  const replacing = form.get("intent") === "replace";
  const name = replacing ? null : readName(form);
  if (!replacing && !name) return { error: invalidName, field: "name" };
  if (!(file instanceof File) || file.size === 0) return fileFailure("no_file");
  if (file.size > maxBytes) return fileFailure("file_too_large");

  // The API reads "name" before "file", so the name goes in first.
  const upload = new FormData();
  if (name) upload.set("name", name);
  upload.set("file", file);
  const { error, response } = replacing
    ? await api.POST("/brands/{brandId}/scenes/{sceneId}/versions", {
        params: { path: { brandId, sceneId: Number(form.get("sceneId")) } },
        body: { file: "" }, // the typed body only names the fields; the serializer sends the real ones
        bodySerializer: () => upload,
      })
    : await api.POST("/brands/{brandId}/scenes", { params: { path: { brandId } }, body: { name: name!, file: "" }, bodySerializer: () => upload });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  if (error.error === "name_taken" || error.error === "invalid_input") {
    return { error: error.error === "name_taken" ? errorMessage("name_taken") : invalidName, field: "name" };
  }
  return fileFailure(error.error);
}

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
const number = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });

function formatSize(bytes: number) {
  return bytes < 1024 * 1024 ? `${number.format(bytes / 1024)} KB` : `${number.format(bytes / 1024 / 1024)} MB`;
}

type Scene = Awaited<ReturnType<typeof scenesLoader>>["scenes"][number];

/** A Brand's Scene library as a gallery. Without `canManage` it is read-only: no change control is rendered. */
export function ScenesPage() {
  const { brand, canManage, scenes } = useLoaderData<typeof scenesLoader>();
  const preview = (scene: Scene, version: number) => `/api/v1/brands/${brand.id}/scenes/${scene.id}/versions/${version}/preview`;
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Scene"
        description={
          canManage
            ? `Referensi latar milik ${brand.name}. Mengganti gambar membuat versi baru; versi lama dan Shot yang memakainya tidak berubah.`
            : `Anda hanya bisa melihat Scene milik ${brand.name}.`
        }
        actions={
          canManage ? (
            <SceneDialog
              title="Tambah Scene"
              description={`Scene baru dibuat di ${brand.name}. Gambar ini menjadi versi 1.`}
              submitLabel="Simpan Scene"
              savedMessage="Scene tersimpan."
              hidden={{ intent: "create" }}
              withName
              trigger={
                <Button className="max-md:h-11">
                  <PlusIcon data-icon="inline-start" />
                  Tambah Scene
                </Button>
              }
            />
          ) : undefined
        }
      />

      {scenes.length === 0 ? (
        <EmptyState
          title="Belum ada Scene"
          description={
            canManage
              ? "Tambahkan referensi latar, misalnya dapur, kafe, atau ruang podcast, supaya keyframe terlihat nyata."
              : "Scene yang ditambahkan Editor akan tampil di sini."
          }
        />
      ) : (
        <EntityGrid>
          {scenes.map((s) => {
            const latest = s.versions[0]!;
            return (
              <li key={s.id} className="flex">
                <Card className="w-full pt-0">
                  <AspectRatio ratio={16 / 10} className="bg-muted">
                    {latest.purgeState === "available" ? (
                      <img src={preview(s, latest.version)} alt={`Gambar Scene ${s.name}, versi ${latest.version}`} className="absolute inset-0 size-full object-cover" />
                    ) : (
                      <PurgedMedia />
                    )}
                  </AspectRatio>
                  <CardHeader>
                    <CardTitle className="break-words">{s.name}</CardTitle>
                    <CardDescription>{usage(latest.usageCount)}</CardDescription>
                    <CardAction>
                      <StatusBadge tone="info">Versi {latest.version}</StatusBadge>
                    </CardAction>
                  </CardHeader>
                  <CardFooter className="mt-auto flex-wrap gap-2">
                    <VersionsDialog scene={s} preview={preview} />
                    {canManage ? (
                      <SceneDialog
                        title={`Ganti gambar ${s.name}`}
                        description="Gambar baru menjadi versi berikutnya. Versi sebelumnya tidak berubah."
                        submitLabel="Simpan versi baru"
                        savedMessage="Versi baru tersimpan."
                        hidden={{ intent: "replace", sceneId: String(s.id) }}
                        trigger={
                          <Button variant="outline" size="sm" aria-label={`Ganti gambar ${s.name}`} className="max-md:h-11">
                            <ImagePlusIcon data-icon="inline-start" />
                            Ganti
                          </Button>
                        }
                      />
                    ) : null}
                  </CardFooter>
                </Card>
              </li>
            );
          })}
        </EntityGrid>
      )}
    </div>
  );
}

const usage = (shots: number) => `Dipakai di ${shots} Shot`;

/** Every version of a Scene, newest first, each with the number of Shots that use it. */
function VersionsDialog({ scene, preview }: { scene: Scene; preview: (scene: Scene, version: number) => string }) {
  return (
    <Dialog>
      <DialogTrigger
        render={
          <Button variant="outline" size="sm" aria-label={`Riwayat versi ${scene.name}`} className="max-md:h-11">
            <HistoryIcon data-icon="inline-start" />
            Riwayat
          </Button>
        }
      />
      <DialogContent className="max-h-[85svh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{`Riwayat versi ${scene.name}`}</DialogTitle>
          <DialogDescription>Setiap versi tersimpan permanen. Shot tetap memakai versi yang dipilihnya.</DialogDescription>
        </DialogHeader>
        <DataList>
          {scene.versions.map((v) => (
            <DataListRow
              key={v.version}
              title={
                <span className="flex flex-wrap items-center gap-2">
                  Versi {v.version}
                  <span className="text-meta font-normal text-muted-foreground">{usage(v.usageCount)}</span>
                </span>
              }
              meta={
                <>
                  <span className="block break-words">{v.filename}</span>
                  <span className="block">
                    {v.width}×{v.height}, {formatSize(v.size)}
                  </span>
                  <span className="block">
                    Diunggah {v.createdBy ? <>oleh <span className="break-all">{v.createdBy}</span> </> : null}pada {dateTime.format(new Date(v.createdAt))}
                  </span>
                  {v.purgeState === "available" ? null : (
                    <span className="mt-1 block">
                      <StatusBadge tone="neutral">Media sudah di-Purge</StatusBadge>
                    </span>
                  )}
                </>
              }
              leading={
                v.purgeState !== "available" ? undefined : (
                  <a
                    href={preview(scene, v.version)}
                    target="_blank"
                    rel="noreferrer"
                    aria-label={`Buka gambar ${v.filename}, versi ${v.version}`}
                    className="block w-24 shrink-0 self-start rounded-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                  >
                    <AspectRatio ratio={16 / 10} className="overflow-hidden rounded-lg bg-muted">
                      <img src={preview(scene, v.version)} alt="" className="absolute inset-0 size-full object-cover" />
                    </AspectRatio>
                  </a>
                )
              }
            />
          ))}
        </DataList>
      </DialogContent>
    </Dialog>
  );
}
