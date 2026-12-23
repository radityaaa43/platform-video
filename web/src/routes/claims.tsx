import { PlusIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { ClaimDialog, type Product } from "@/routes/claim-dialog";
import { RevokeDialog } from "@/routes/revoke-dialog";
import { formatPeriod, invalidPeriod, readPeriod, rightsStatusLabel, rightsStatusTone, type RightsResult } from "@/routes/rights-format";
import { errorMessage } from "@/messages";

export async function claimsLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [claims, catalog] = await Promise.all([api.GET("/brands/{brandId}/claims", { params: { path } }), api.GET("/brands/{brandId}/products", { params: { path } })]);
  if (claims.response.status === 401) throw redirect("/login");
  if (!claims.data || !catalog.data) throw new Response(null, { status: claims.data ? catalog.response.status : claims.response.status });
  return { ...claims.data, products: catalog.data.products };
}

const missing = { text: "Isi teks klaim.", sources: "Isi sedikitnya satu sumber, satu per baris.", scope: "Pilih sedikitnya satu Product atau SKU untuk cakupan ini." };

/** The form's `intent` says which request this is: a new Claim, a new version of the Claim in `claimId`, or its revocation. */
export async function claimsAction({ params, request }: ActionFunctionArgs): Promise<RightsResult> {
  const form = await request.formData();
  const brandId = Number(params.brandId);
  const claimId = Number(form.get("claimId"));
  const intent = form.get("intent");
  if (intent === "revoke") {
    const { error, response } = await api.POST("/brands/{brandId}/claims/{claimId}/revoke", { params: { path: { brandId, claimId } } });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true };
  }

  const text = String(form.get("text") ?? "").trim();
  const sources = String(form.get("sources") ?? "")
    .split("\n")
    .map((s) => s.trim())
    .filter(Boolean);
  const kind = (["brand", "products", "skus"] as const).find((k) => k === form.get("scopeKind"));
  if (!kind) return { error: errorMessage("invalid_input") };
  const productIds = kind === "products" ? form.getAll("productId").map(Number) : [];
  const skuIds = kind === "skus" ? form.getAll("skuId").map(Number) : [];
  const period = readPeriod(form);
  if (!text) return { error: missing.text };
  if (sources.length === 0) return { error: missing.sources };
  if (kind !== "brand" && productIds.length + skuIds.length === 0) return { error: missing.scope };
  if (!period) return { error: invalidPeriod };

  const body = { text, sources, scope: { kind, productIds, skuIds }, ...period };
  const { error, response } =
    intent === "version"
      ? await api.POST("/brands/{brandId}/claims/{claimId}/versions", { params: { path: { brandId, claimId } }, body })
      : await api.POST("/brands/{brandId}/claims", { params: { path: { brandId } }, body });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}

/** Names what a Claim covers, from the Brand's catalog. */
function scopeSummary(scope: { kind: string; productIds: number[]; skuIds: number[] }, products: Product[]): string {
  if (scope.kind === "brand") return "Seluruh Brand";
  if (scope.kind === "products") return "Product: " + scope.productIds.map((id) => products.find((p) => p.id === id)?.name ?? `#${id}`).join(", ");
  const skus = products.flatMap((p) => p.skus.map((k) => ({ ...k, product: p.name })));
  return "SKU: " + scope.skuIds.map((id) => skus.find((k) => k.id === id)).map((k, i) => (k ? `${k.product} / ${k.name}` : `#${scope.skuIds[i]}`)).join(", ");
}

/** A Brand's Approved Claims. Without `canManage` the page is read-only: no change control is rendered. */
export function ClaimsPage() {
  const { brand, canManage, claims, products } = useLoaderData<typeof claimsLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Klaim yang disetujui"
        description={
          canManage
            ? "Klaim yang disetujui adalah satu-satunya klaim yang boleh diucapkan dalam naskah dan caption."
            : "Anda hanya bisa melihat klaim yang disetujui di Brand ini."
        }
        actions={
          canManage ? (
            <ClaimDialog
              title="Tambah klaim yang disetujui"
              description={`Klaim baru dicatat sebagai versi 1 di ${brand.name}.`}
              submitLabel="Simpan klaim"
              hidden={{ intent: "create" }}
              products={products}
              trigger={
                <Button className="max-md:h-11">
                  <PlusIcon data-icon="inline-start" />
                  Tambah klaim
                </Button>
              }
            />
          ) : undefined
        }
      />

      {claims.length === 0 ? (
        <EmptyState
          title="Belum ada klaim yang disetujui"
          description={canManage ? "Klaim yang Anda catat akan tampil di sini, lengkap dengan cakupan dan masa berlakunya." : "Klaim yang dicatat Account Manager akan tampil di sini."}
        />
      ) : (
        <DataList>
          {claims.map((c) => {
            const v = c.versions[0]!;
            return (
              <DataListRow
                key={c.id}
                title={v.text}
                meta={
                  <>
                    <span className="block break-words">{scopeSummary(v.scope, products)}</span>
                    <span className="block">Berlaku {formatPeriod(v.validFrom, v.validUntil)}</span>
                    <span className="block break-words">Sumber: {v.sources.join("; ")}</span>
                    <span className="block">Versi {v.version}</span>
                  </>
                }
                trailing={
                  <>
                    <StatusBadge tone={rightsStatusTone[c.status]}>{rightsStatusLabel[c.status]}</StatusBadge>
                    {canManage && c.status !== "revoked" ? (
                      <>
                        <ClaimDialog
                          title="Versi baru klaim yang disetujui"
                          description="Versi baru menggantikan isi klaim mulai sekarang. Versi sebelumnya tetap tersimpan."
                          submitLabel="Simpan versi baru"
                          hidden={{ intent: "version", claimId: String(c.id) }}
                          products={products}
                          from={v}
                          trigger={
                            <Button variant="outline" size="sm" aria-label={`Versi baru untuk klaim ${v.text}`} className="max-md:h-11">
                              Versi baru
                            </Button>
                          }
                        />
                        <RevokeDialog
                          title="Cabut klaim yang disetujui"
                          description={`Klaim "${v.text}" tidak boleh dipakai lagi, untuk SKU dan waktu mana pun. Tindakan ini tidak bisa dibatalkan.`}
                          confirmLabel="Cabut klaim"
                          hidden={{ intent: "revoke", claimId: String(c.id) }}
                          trigger={
                            <Button variant="destructive" size="sm" aria-label={`Cabut klaim ${v.text}`} className="max-md:h-11">
                              Cabut
                            </Button>
                          }
                        />
                      </>
                    ) : null}
                  </>
                }
              />
            );
          })}
        </DataList>
      )}
    </div>
  );
}
