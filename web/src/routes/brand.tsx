import { EllipsisIcon, ShieldCheckIcon, UserCheckIcon } from "lucide-react";
import { useState } from "react";
import { Link, redirect, useFetcher, useLoaderData, useRouteLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api, type BrandRole } from "@/api/client";
import { Monogram } from "@/design-system/components/monogram";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatTile, StatGrid } from "@/design-system/components/stat-tile";
import { StatusBadge, type Tone } from "@/design-system/components/status-badge";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/design-system/ui/dropdown-menu";
import { toast } from "@/design-system/ui/sonner";
import { useBrandRoles } from "@/lib/brand-roles";
import { money } from "@/lib/money";
import { brandRoleLabel, errorMessage, invitationStatusLabel } from "@/messages";
import type { appLoader } from "@/routes/app-layout";
import { AssignmentDialog, RoleChip, type AssignResult } from "@/routes/assignment-dialog";
import type { clientLoader } from "@/routes/client";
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
    if (error) return { error: errorMessage(error.error) };
    toast("Undangan dibatalkan.");
    return { ok: true };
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
  const body = { email, role: role as BrandRole, selectInMandate: form.get("selectInMandate") === "on" };
  if (form.get("intent") === "grant") {
    const { error, response } = await api.POST("/brands/{brandId}/assignments", { params: { path: { brandId } }, body });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error), ...(error.error === "user_not_found" ? { field: "email" as const } : {}) } : { ok: true };
  }
  const { data, error, response } = await api.POST("/brands/{brandId}/invitations", {
    params: { path: { brandId } },
    body,
  });
  if (response.status === 401) throw redirect("/login");
  if (error || !data?.link) return { error: errorMessage(error?.error) };
  return { invited: { email: data.email, role: data.role, link: data.link } };
}

const invitationTone: Record<string, Tone> = { pending: "waiting", accepted: "pass", expired: "fail", revoked: "neutral" };

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

export function BrandPage() {
  const { brand, invitableRoles, members, invitations, cost } = useLoaderData<typeof brandLoader>();
  const clientName = useRouteLoaderData<typeof clientLoader>("client")?.name ?? "Client";
  const me = useRouteLoaderData<typeof appLoader>("app")?.user;
  // With no member yet the empty state carries this button, so the page never shows two.
  const canManageMandate = useBrandRoles(brand.id).includes("account_manager");
  const invite = <InviteDialog roles={invitableRoles} brandName={brand.name} canManageMandate={canManageMandate} />;
  // The two secondary actions sit in a menu and open their dialogs from there.
  const [dialog, setDialog] = useState<"grant" | "self" | null>(null);
  const dialogProps = (which: "grant" | "self") => ({ open: dialog === which, onOpenChange: (open: boolean) => setDialog(open ? which : null) });
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/clients/${brand.clientId}`, label: clientName }}
        leading={<Monogram id={brand.id} name={brand.name} className="size-16 rounded-[0.875rem] text-[1.375rem]" />}
        title={brand.name}
        description="Siapa yang punya akses ke Brand ini, dan undangan yang masih berjalan."
        actions={
          <>
            {members.some((m) => m.email === me?.email) ? (
              <Button variant="outline" className="max-md:h-11" render={<Link to={`/brands/${brand.id}/settings`} />}>
                Pengaturan Brand
              </Button>
            ) : null}
            {members.length > 0 ? invite : null}
            <DropdownMenu>
              <DropdownMenuTrigger render={<Button variant="outline" size="icon" aria-label="Aksi lain" className="max-md:size-11" />}>
                <EllipsisIcon />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="min-w-48">
                <DropdownMenuItem onClick={() => setDialog("grant")}>
                  <UserCheckIcon />
                  Beri akses
                </DropdownMenuItem>
                {me?.agencyRole === "agency_admin" ? (
                  <DropdownMenuItem onClick={() => setDialog("self")}>
                    <ShieldCheckIcon />
                    Tetapkan diri saya
                  </DropdownMenuItem>
                ) : null}
              </DropdownMenuContent>
            </DropdownMenu>
            <AssignmentDialog roles={invitableRoles} brandName={brand.name} canManageMandate={canManageMandate} {...dialogProps("grant")} />
            {me?.agencyRole === "agency_admin" ? (
              <AssignmentDialog roles={invitableRoles.filter((r) => r !== "account_manager")} brandName={brand.name} self={{ email: me.email }} {...dialogProps("self")} />
            ) : null}
          </>
        }
      />

      {cost ? (
        <StatGrid>
          <StatTile label="Biaya Brand" value={money(cost.actualMicros)} hint={`Perkiraan ${money(cost.estimatedMicros)}. Hanya informasi, tidak menghentikan produksi.`} />
        </StatGrid>
      ) : null}

      <Section title="Anggota">
        {members.length === 0 ? (
          <EmptyState title="Belum ada anggota" description="Orang yang menerima undangan ke Brand ini akan tampil di sini beserta perannya." action={invite} />
        ) : (
          <DataList>
            {members.map((m) => (
              <DataListRow
                key={m.userId}
                title={<span className="break-all">{m.email}</span>}
                trailing={m.roles.map((r) => (
                  <RoleChip key={r} userId={m.userId} email={m.email} role={r} revocable={invitableRoles.includes(r)} />
                ))}
              />
            ))}
          </DataList>
        )}
      </Section>

      <Section title="Undangan">
        {invitations.length === 0 ? (
          <EmptyState title="Belum ada undangan" description="Undangan yang Anda buat tampil di sini, lengkap dengan statusnya." />
        ) : (
          <DataList>
            {invitations.map((i) => (
              <DataListRow
                key={i.id}
                title={<span className="break-all">{i.email}</span>}
                meta={i.status === "pending" || i.status === "expired" ? `Berlaku sampai ${dateTime.format(new Date(i.expiresAt))}` : undefined}
                trailing={
                  <>
                    <Badge variant="secondary">{brandRoleLabel[i.role]}</Badge>
                    <StatusBadge tone={invitationTone[i.status]}>{invitationStatusLabel[i.status]}</StatusBadge>
                    {i.status === "pending" ? <RevokeButton id={i.id} email={i.email} /> : null}
                  </>
                }
              />
            ))}
          </DataList>
        )}
      </Section>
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
      <Button type="submit" variant="destructive" size="sm" loading={fetcher.state !== "idle"} aria-label={`Cabut undangan untuk ${email}`} className="max-md:h-11">
        Cabut
      </Button>
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
    </fetcher.Form>
  );
}
