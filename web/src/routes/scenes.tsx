import { ChevronLeftIcon, HistoryIcon, ImagePlusIcon, PlusIcon } from "lucide-react";
import { Link, redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { AspectRatio } from "@/components/ui/aspect-ratio";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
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
    <div className="flex w-full max-w-5xl flex-col gap-6">
      <Link to="/brands" className="flex items-center gap-1 self-start text-sm font-medium text-primary underline-offset-4 hover:underline max-md:min-h-11">
        <ChevronLeftIcon className="size-4" aria-hidden="true" />
        Brand saya
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-title font-semibold break-words">Scene</h1>
          <p className="text-muted-foreground">
            {canManage
              ? `Referensi latar milik ${brand.name}. Mengganti gambar membuat versi baru; versi lama dan Shot yang memakainya tidak berubah.`
              : `Anda hanya bisa melihat Scene milik ${brand.name}.`}
          </p>
        </div>
        {canManage ? (
          <SceneDialog
            title="Tambah Scene"
            description={`Scene baru dibuat di ${brand.name}. Gambar ini menjadi versi 1.`}
            submitLabel="Simpan Scene"
            hidden={{ intent: "create" }}
            withName
            trigger={
              <Button className="max-md:h-11">
                <PlusIcon data-icon="inline-start" />
                Tambah Scene
              </Button>
            }
          />
        ) : null}
      </div>

      {scenes.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Belum ada Scene</EmptyTitle>
            <EmptyDescription>
              {canManage
                ? "Tambahkan referensi latar, misalnya dapur, kafe, atau ruang podcast, supaya keyframe terlihat nyata."
                : "Scene yang ditambahkan Editor akan tampil di sini."}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {scenes.map((s) => {
            const latest = s.versions[0]!;
            return (
              <li key={s.id} className="flex">
                <Card className="w-full">
                  <AspectRatio ratio={16 / 10} className="bg-muted">
                    <img src={preview(s, latest.version)} alt={`Gambar Scene ${s.name}, versi ${latest.version}`} className="absolute inset-0 size-full object-cover" />
                  </AspectRatio>
                  <CardHeader>
                    <CardTitle className="break-words">{s.name}</CardTitle>
                    <CardDescription>{usage(latest.usageCount)}</CardDescription>
                    <CardAction>
                      <Badge variant="secondary">Versi {latest.version}</Badge>
                    </CardAction>
                  </CardHeader>
                  <CardFooter className="mt-auto flex-wrap gap-2">
                    <VersionsDialog scene={s} preview={preview} />
                    {canManage ? (
                      <SceneDialog
                        title={`Ganti gambar ${s.name}`}
                        description="Gambar baru menjadi versi berikutnya. Versi sebelumnya tidak berubah."
                        submitLabel="Simpan versi baru"
                        hidden={{ intent: "replace", sceneId: String(s.id) }}
                        trigger={
                          <Button variant="outline" size="sm" aria-label={`Ganti gambar ${s.name}`} className="max-md:h-11">
                            <ImagePlusIcon data-icon="inline-start" />
                            Ganti gambar
                          </Button>
                        }
                      />
                    ) : null}
                  </CardFooter>
                </Card>
              </li>
            );
          })}
        </ul>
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
            {scene.versions.length} versi
          </Button>
        }
      />
      <DialogContent className="max-h-[85svh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{`Riwayat versi ${scene.name}`}</DialogTitle>
          <DialogDescription>Setiap versi tersimpan permanen. Shot tetap memakai versi yang dipilihnya.</DialogDescription>
        </DialogHeader>
        <ul className="flex flex-col divide-y">
          {scene.versions.map((v) => (
            <li key={v.version} className="flex gap-4 py-3 first:pt-0 last:pb-0">
              <a
                href={preview(scene, v.version)}
                target="_blank"
                rel="noreferrer"
                aria-label={`Buka gambar ${v.filename}, versi ${v.version}`}
                className="block w-28 shrink-0 rounded-lg focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              >
                <AspectRatio ratio={16 / 10} className="overflow-hidden rounded-lg bg-muted">
                  <img src={preview(scene, v.version)} alt="" className="absolute inset-0 size-full object-cover" />
                </AspectRatio>
              </a>
              <div className="flex min-w-0 flex-col gap-1 text-sm">
                <span className="flex flex-wrap items-center gap-2">
                  <Badge variant="secondary">Versi {v.version}</Badge>
                  <span className="font-medium">{usage(v.usageCount)}</span>
                </span>
                <span className="break-words">{v.filename}</span>
                <span className="text-muted-foreground">
                  {v.width}×{v.height}, {formatSize(v.size)}
                </span>
                <span className="text-muted-foreground">
                  Diunggah oleh <span className="break-all">{v.createdBy}</span> pada {dateTime.format(new Date(v.createdAt))}
                </span>
              </div>
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
