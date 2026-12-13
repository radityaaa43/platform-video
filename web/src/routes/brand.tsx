import { ChevronLeftIcon } from "lucide-react";
import { Link, redirect, useFetcher, useLoaderData, useRouteLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api, type BrandRole } from "@/api/client";
import { Monogram } from "@/components/monogram";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Spinner } from "@/components/ui/spinner";
import { brandRoleLabel, errorMessage, invitationStatusLabel } from "@/messages";
import { AssignmentDialog, RoleChip, type AssignResult } from "@/routes/assignment-dialog";
import type { appLoader } from "@/routes/app-layout";
import { InviteDialog, type InviteResult } from "@/routes/invite-dialog";

export async function brandLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/members", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The form's `intent` says which request this is: invite, revoke an Invitation, grant a role or take one away. */
export async function brandAction({ params, request }: ActionFunctionArgs): Promise<InviteResult | AssignResult> {
  const form = await request.formData();
  const brandId = Number(params.brandId);
  if (form.get("intent") === "revoke") {
    const { error, response } = await api.DELETE("/brands/{brandId}/invitations/{invitationId}", {
      params: { path: { brandId, invitationId: Number(form.get("invitationId")) } },
    });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true };
  }
  if (form.get("intent") === "unassign") {
    const { error, response } = await api.DELETE("/brands/{brandId}/assignments/{userId}/{role}", {
      params: { path: { brandId, userId: Number(form.get("userId")), role: String(form.get("role")) as BrandRole } },
    });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true };
  }
  const email = String(form.get("email") ?? "").trim();
  const role = String(form.get("role") ?? "");
  if (!/^[^\s@]+@[^\s@]+$/.test(email)) return { error: "Isi alamat email yang valid, misalnya nama@perusahaan.com.", field: "email" };
  if (!(role in brandRoleLabel)) return { error: "Pilih satu peran.", field: "role" };
  if (form.get("intent") === "grant") {
    const { error, response } = await api.POST("/brands/{brandId}/assignments", { params: { path: { brandId } }, body: { email, role: role as BrandRole } });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error), ...(error.error === "user_not_found" ? { field: "email" as const } : {}) } : { ok: true };
  }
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
  const me = useRouteLoaderData<typeof appLoader>("app")?.user;
  return (
    <div className="flex w-full max-w-5xl flex-col gap-6">
      <Link
        to={`/clients/${brand.clientId}`}
        className="flex items-center gap-1 self-start text-sm font-medium text-primary underline-offset-4 hover:underline max-md:min-h-11"
      >
        <ChevronLeftIcon className="size-4" aria-hidden="true" />
        Client
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex min-w-0 items-center gap-4">
          <Monogram id={brand.id} name={brand.name} className="size-14 rounded-xl text-lg" />
          <div className="flex min-w-0 flex-col gap-1">
            <h1 className="text-title font-semibold break-words">{brand.name}</h1>
            <p className="text-muted-foreground">Siapa yang punya akses ke Brand ini, dan undangan yang masih berjalan.</p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {me?.agencyRole === "agency_admin" ? (
            <AssignmentDialog roles={invitableRoles.filter((r) => r !== "account_manager")} brandName={brand.name} self={{ email: me.email }} />
          ) : null}
          <AssignmentDialog roles={invitableRoles} brandName={brand.name} />
          <InviteDialog roles={invitableRoles} brandName={brand.name} />
        </div>
      </div>

      <h2 className="text-lg font-semibold">Anggota</h2>
      {members.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Belum ada anggota</EmptyTitle>
            <EmptyDescription>Orang yang menerima undangan ke Brand ini akan tampil di sini beserta perannya.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y rounded-container border bg-card">
          {members.map((m) => (
            <li key={m.userId} className="flex flex-wrap items-center justify-between gap-2 p-4">
              <span className="font-medium break-all">{m.email}</span>
              <span className="flex flex-wrap items-start gap-1">
                {m.roles.map((r) => (
                  <RoleChip key={r} userId={m.userId} email={m.email} role={r} revocable={invitableRoles.includes(r)} />
                ))}
              </span>
            </li>
          ))}
        </ul>
      )}

      <h2 className="text-lg font-semibold">Undangan</h2>
      {invitations.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Belum ada undangan</EmptyTitle>
            <EmptyDescription>Undangan yang Anda buat tampil di sini, lengkap dengan statusnya.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y rounded-container border bg-card">
          {invitations.map((i) => (
            <li key={i.id} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 p-4">
              <div className="flex min-w-0 flex-col gap-1">
                <span className="font-medium break-all">{i.email}</span>
                {i.status === "pending" || i.status === "expired" ? (
                  <span className="text-sm text-muted-foreground">Berlaku sampai {dateTime.format(new Date(i.expiresAt))}</span>
                ) : null}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="outline">{brandRoleLabel[i.role]}</Badge>
                <Badge variant={i.status === "pending" ? "default" : "secondary"}>{invitationStatusLabel[i.status]}</Badge>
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
      <Button type="submit" variant="outline" size="sm" disabled={fetcher.state !== "idle"} aria-label={`Batalkan undangan untuk ${email}`} className="max-md:h-11">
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
