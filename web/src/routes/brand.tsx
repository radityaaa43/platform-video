import { ChevronLeftIcon } from "lucide-react";
import { Link, redirect, useFetcher, useLoaderData, useRouteLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api, type BrandRole } from "@/api/client";
import { Monogram } from "@/components/monogram";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Spinner } from "@/components/ui/spinner";
import { toast } from "@/lib/toast";
import { brandRoleLabel, errorMessage, invitationStatusLabel } from "@/messages";
import type { clientLoader } from "@/routes/client";
import { InviteDialog, type InviteResult } from "@/routes/invite-dialog";

export async function brandLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/members", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The form's `intent` says which request this is: invite someone, or revoke a pending Invitation. */
export async function brandAction({ params, request }: ActionFunctionArgs): Promise<InviteResult | { ok: true } | { error: string }> {
  const form = await request.formData();
  const brandId = Number(params.brandId);
  if (form.get("intent") === "revoke") {
    const { error, response } = await api.DELETE("/brands/{brandId}/invitations/{invitationId}", {
      params: { path: { brandId, invitationId: Number(form.get("invitationId")) } },
    });
    if (response.status === 401) throw redirect("/login");
    if (error) return { error: errorMessage(error.error) };
    toast("Undangan dibatalkan.");
    return { ok: true };
  }
  const email = String(form.get("email") ?? "").trim();
  const role = String(form.get("role") ?? "");
  if (!/^[^\s@]+@[^\s@]+$/.test(email)) return { error: "Isi alamat email yang valid, misalnya nama@perusahaan.com.", field: "email" };
  if (!(role in brandRoleLabel)) return { error: "Pilih satu peran.", field: "role" };
  const { data, error, response } = await api.POST("/brands/{brandId}/invitations", {
    params: { path: { brandId } },
    body: { email, role: role as BrandRole },
  });
  if (response.status === 401) throw redirect("/login");
  if (error || !data?.link) return { error: errorMessage(error?.error) };
  return { invited: { email: data.email, role: data.role, link: data.link } };
}

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

export function BrandPage() {
  const { brand, invitableRoles, members, invitations } = useLoaderData<typeof brandLoader>();
  const clientName = useRouteLoaderData<typeof clientLoader>("client")?.name ?? "Client";
  return (
    <div className="flex w-full flex-col gap-6">
      <Link
        to={`/clients/${brand.clientId}`}
        className="flex items-center gap-1.5 self-start text-sm font-medium text-muted-foreground hover:text-foreground md:hidden max-md:min-h-11"
      >
        <ChevronLeftIcon className="size-4" aria-hidden="true" />
        {clientName}
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex min-w-0 items-center gap-4">
          <Monogram id={brand.id} name={brand.name} className="size-16 rounded-[0.875rem] text-[1.375rem]" />
          <div className="flex min-w-0 flex-col gap-1.5">
            <h1 className="text-title break-words">{brand.name}</h1>
            <p className="text-muted-foreground">Siapa yang punya akses ke Brand ini, dan undangan yang masih berjalan.</p>
          </div>
        </div>
        <InviteDialog roles={invitableRoles} brandName={brand.name} />
      </div>

      <h2 className="-mb-2 text-section">Anggota</h2>
      {members.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>Belum ada anggota</EmptyTitle>
            <EmptyDescription>Orang yang menerima undangan ke Brand ini akan tampil di sini beserta perannya.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y border-y">
          {members.map((m) => (
            <li key={m.userId} className="flex flex-wrap items-center justify-between gap-2 py-3.5">
              <span className="font-semibold break-all">{m.email}</span>
              <span className="flex flex-wrap gap-1">
                {m.roles.map((r) => (
                  <Badge key={r} variant="secondary">
                    {brandRoleLabel[r]}
                  </Badge>
                ))}
              </span>
            </li>
          ))}
        </ul>
      )}

      <h2 className="-mb-2 text-section">Undangan</h2>
      {invitations.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>Belum ada undangan</EmptyTitle>
            <EmptyDescription>Undangan yang Anda buat tampil di sini, lengkap dengan statusnya.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y border-y">
          {invitations.map((i) => (
            <li key={i.id} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3.5">
              <div className="flex min-w-0 flex-col gap-1">
                <span className="font-semibold break-all">{i.email}</span>
                {i.status === "pending" || i.status === "expired" ? (
                  <span className="text-meta text-muted-foreground">Berlaku sampai {dateTime.format(new Date(i.expiresAt))}</span>
                ) : null}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="secondary">{brandRoleLabel[i.role]}</Badge>
                <Badge variant={i.status === "pending" ? "warning" : "secondary"}>{invitationStatusLabel[i.status]}</Badge>
                {i.status === "pending" ? <RevokeButton id={i.id} email={i.email} /> : null}
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function RevokeButton({ id, email }: { id: number; email: string }) {
  const fetcher = useFetcher<{ ok: true } | { error: string }>();
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  return (
    <fetcher.Form method="post" className="flex flex-col gap-2">
      <input type="hidden" name="intent" value="revoke" />
      <input type="hidden" name="invitationId" value={id} />
      <Button type="submit" variant="destructive" size="sm" disabled={fetcher.state !== "idle"} aria-label={`Batalkan undangan untuk ${email}`} className="max-md:h-11">
        {fetcher.state !== "idle" ? <Spinner data-icon="inline-start" /> : null}
        Batalkan
      </Button>
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
    </fetcher.Form>
  );
}
