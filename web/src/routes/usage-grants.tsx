import { PlusIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { errorMessage } from "@/messages";
import { GrantDialog } from "@/routes/grant-dialog";
import { RevokeDialog } from "@/routes/revoke-dialog";
import { assetKindLabel, assetKindName, formatPeriod, fromLocalInput, rightsStatusLabel, rightsStatusTone, type GrantErrors, type GrantResult } from "@/routes/rights-format";

export async function grantsLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/usage-grants", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The form's `intent` says which request this is: a new Usage Grant, or the revocation of the grant in `grantId`. */
export async function grantsAction({ params, request }: ActionFunctionArgs): Promise<GrantResult> {
  const form = await request.formData();
  const brandId = Number(params.brandId);
  if (form.get("intent") === "revoke") {
    const { error, response } = await api.POST("/brands/{brandId}/usage-grants/{grantId}/revoke", { params: { path: { brandId, grantId: Number(form.get("grantId")) } } });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true };
  }

  const assetKind = (["character", "voice"] as const).find((k) => k === form.get("assetKind"));
  const assetId = Number(form.get("assetId"));
  const scope = String(form.get("scope") ?? "").trim();
  const validFrom = fromLocalInput(form.get("validFrom"));
  const validUntil = fromLocalInput(form.get("validUntil"));
  if (!assetKind) return { error: errorMessage("invalid_input") };
  const errors: GrantErrors = {};
  if (!assetId) errors.assetId = `Pilih satu ${assetKindName[assetKind]}.`;
  if (!scope) errors.scope = "Isi lingkup izin.";
  if (!validFrom) errors.validFrom = "Isi tanggal mulai.";
  if (!validUntil) errors.validUntil = "Isi tanggal berakhir.";
  else if (validFrom && validUntil <= validFrom) errors.validUntil = "Pilih tanggal berakhir setelah tanggal mulai.";
  if (Object.keys(errors).length > 0 || !validFrom || !validUntil) return { errors };
  const { error, response } = await api.POST("/brands/{brandId}/usage-grants", { params: { path: { brandId } }, body: { assetKind, assetId, scope, validFrom, validUntil } });
  if (response.status === 401) throw redirect("/login");
  // The other fields are checked above, so what the server refuses as invalid is the asset.
  if (error?.error === "invalid_input") return { errors: { assetId: `${assetKindName[assetKind]} ini tidak bisa dipilih. Pilih yang lain.` } };
  return error ? { error: errorMessage(error.error) } : { ok: true };
}

/** The asset a grant covers, as words: "Voice (suara) Nadia Indonesia". A grant may cite an asset that is gone ("aset tidak ditemukan", asset not found). */
const assetLabel = (g: { assetKind: string; assetName: string | null }) =>
  g.assetName ? `${assetKindLabel[g.assetKind]} ${g.assetName}` : `${assetKindLabel[g.assetKind]}, aset tidak ditemukan`;

/** A Brand's Usage Grants. Without `canManage` the page is read-only: no change control is rendered. */
export function UsageGrantsPage() {
  const { brand, canManage, grants, grantable } = useLoaderData<typeof grantsLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Izin pakai"
        description={canManage ? "Izin pakai mencatat Character atau Voice milik Agency yang boleh dipakai Brand ini." : "Anda hanya bisa melihat izin pakai di Brand ini."}
        actions={
          canManage ? (
            <GrantDialog
              brandName={brand.name}
              assets={grantable}
              trigger={
                <Button className="max-md:h-11">
                  <PlusIcon data-icon="inline-start" />
                  Catat izin pakai
                </Button>
              }
            />
          ) : undefined
        }
      />

      {grants.length === 0 ? (
        <EmptyState
          title="Belum ada izin pakai"
          description={canManage ? "Izin yang Anda catat akan tampil di sini, lengkap dengan lingkup dan masa berlakunya." : "Izin yang dicatat Agency akan tampil di sini."}
        />
      ) : (
        <DataList>
          {grants.map((g) => (
            <DataListRow
              key={g.id}
              title={
                <>
                  {g.assetName ?? assetKindLabel[g.assetKind]} <span className="text-muted-foreground">{g.assetName ? assetKindLabel[g.assetKind] : "aset tidak ditemukan"}</span>
                </>
              }
              meta={
                <>
                  <span className="block break-words">{g.scope}</span>
                  <span className="block">Berlaku {formatPeriod(g.validFrom, g.validUntil)}</span>
                </>
              }
              trailing={
                <>
                  <StatusBadge tone={rightsStatusTone[g.status]}>{rightsStatusLabel[g.status]}</StatusBadge>
                  {canManage && g.status !== "revoked" ? (
                    <RevokeDialog
                      title="Cabut izin pakai"
                      description={`Izin ${assetLabel(g)} untuk ${brand.name} dihentikan. Izin lain untuk Character atau Voice yang sama tidak ikut dicabut.`}
                      confirmLabel="Cabut izin"
                      hidden={{ intent: "revoke", grantId: String(g.id) }}
                      trigger={
                        <Button variant="destructive" size="sm" aria-label={`Cabut izin ${assetLabel(g)}`} className="max-md:h-11">
                          Cabut
                        </Button>
                      }
                    />
                  ) : null}
                </>
              }
            />
          ))}
        </DataList>
      )}
    </div>
  );
}
