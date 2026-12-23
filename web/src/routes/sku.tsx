import { DownloadIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { PurgedMedia } from "@/design-system/components/purged-media";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { Badge } from "@/design-system/ui/badge";
import { buttonVariants } from "@/design-system/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/design-system/ui/card";
import { errorMessage } from "@/messages";
import { ReferenceDialog, type ImportResult } from "@/routes/reference-dialog";

const maxBytes = 50 * 1024 * 1024; // the server's limit; it checks again

export async function skuLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId), skuId: Number(params.skuId) };
  // The catalog names the Brand, for the sidebar and the breadcrumb.
  const [sku, refs, catalog] = await Promise.all([
    api.GET("/brands/{brandId}/skus/{skuId}", { params: { path } }),
    api.GET("/brands/{brandId}/skus/{skuId}/references", { params: { path } }),
    api.GET("/brands/{brandId}/products", { params: { path: { brandId: path.brandId } } }),
  ]);
  if (sku.response.status === 401 || refs.response.status === 401 || catalog.response.status === 401) throw redirect("/login");
  if (!sku.data || !refs.data || !catalog.data) {
    const failed = !sku.data ? sku : !refs.data ? refs : catalog;
    throw new Response(null, { status: failed.response.status });
  }
  return { brandId: path.brandId, brand: catalog.data.brand, sku: sku.data, ...refs.data };
}

/** Sends the chosen file to the API as the SKU's next reference version. */
export async function skuAction({ params, request }: ActionFunctionArgs): Promise<ImportResult> {
  const file = (await request.formData()).get("file");
  if (!(file instanceof File) || file.size === 0) return { error: errorMessage("no_file") };
  if (file.size > maxBytes) return { error: errorMessage("file_too_large") };
  const upload = new FormData();
  upload.set("file", file);
  const { error, response } = await api.POST("/brands/{brandId}/skus/{skuId}/references", {
    params: { path: { brandId: Number(params.brandId), skuId: Number(params.skuId) } },
    body: { file: "" }, // the typed body only names the field; the serializer sends the real file
    bodySerializer: () => upload,
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
const number = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });

function formatSize(bytes: number) {
  return bytes < 1024 * 1024 ? `${number.format(bytes / 1024)} KB` : `${number.format(bytes / 1024 / 1024)} MB`;
}

/** A SKU's Product Reference Pack: every imported version, newest first. Without `canManage` it is read-only. */
export function SkuPage() {
  const { brandId, sku, canManage, references } = useLoaderData<typeof skuLoader>();
  const base = `/api/v1/brands/${brandId}/skus/${sku.id}/references`;
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brandId}/products`, label: "Product" }}
        title={sku.name}
        description={
          canManage
            ? "Referensi produk untuk SKU ini. Setiap impor menjadi versi baru; versi lama tidak pernah berubah."
            : "Anda hanya bisa melihat dan mengunduh referensi SKU ini."
        }
        actions={canManage ? <ReferenceDialog skuName={sku.name} /> : undefined}
      />

      {references.length === 0 ? (
        <EmptyState
          title="Belum ada referensi"
          description={canManage ? "Impor foto atau video produk agar Shot berikutnya memakai tampilan produk yang tepat." : "Referensi yang diimpor Editor akan tampil di sini."}
        />
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {references.map((r) => (
            <li key={r.version} className="flex">
              <Card className="w-full">
                <AspectRatio ratio={16 / 9} className="bg-muted">
                  {r.purgeState !== "available" ? (
                    <PurgedMedia />
                  ) : r.kind === "image" ? (
                    <img src={`${base}/${r.version}/preview`} alt={`Pratinjau ${r.filename}, versi ${r.version}`} className="absolute inset-0 size-full object-contain" />
                  ) : (
                    <video src={`${base}/${r.version}/preview`} controls preload="metadata" aria-label={`Video ${r.filename}, versi ${r.version}`} className="absolute inset-0 size-full object-contain" />
                  )}
                </AspectRatio>
                <CardHeader>
                  <CardTitle className="break-words">{r.filename}</CardTitle>
                  <CardDescription>
                    {r.kind === "image" ? "Gambar" : "Video"} {r.width}×{r.height}
                    {r.durationMs ? `, ${number.format(r.durationMs / 1000)} detik` : ""}, {formatSize(r.size)}
                  </CardDescription>
                  <CardAction>
                    <Badge variant="secondary">Versi {r.version}</Badge>
                  </CardAction>
                </CardHeader>
                <CardContent className="text-sm text-muted-foreground">
                  Diimpor {r.importedBy ? <>oleh <span className="break-all text-foreground">{r.importedBy}</span> </> : null}pada {dateTime.format(new Date(r.importedAt))}
                </CardContent>
                {r.purgeState === "available" ? (
                  <CardFooter className="mt-auto">
                    <a href={`${base}/${r.version}/download`} className={buttonVariants({ variant: "outline", size: "sm", className: "max-md:h-11" })} aria-label={`Unduh ${r.filename}, versi ${r.version}`}>
                      <DownloadIcon data-icon="inline-start" />
                      Unduh
                    </a>
                  </CardFooter>
                ) : null}
              </Card>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
