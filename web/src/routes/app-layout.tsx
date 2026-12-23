import { Outlet, redirect, useLoaderData, useMatches, useRevalidator, useRouteLoaderData, type LoaderFunctionArgs } from "react-router";

import { api, ConnectionError, setCsrfToken } from "@/api/client";
import { AppShell } from "@/design-system/components/app-shell";
import { NotificationBell } from "@/design-system/components/notification-bell";
import { buildCrumbs, buildTitle } from "@/lib/crumbs";
import { useLastBrand } from "@/lib/last-brand";
import { forgetAll, LeaveGuard } from "@/lib/unsaved-work";
import { brandRoleLabel, roleLabel } from "@/messages";
import { AssignmentDialog } from "@/routes/assignment-dialog";
import type { brandLoader } from "@/routes/brand";
import type { clientLoader } from "@/routes/client";

/** Every signed-in page loads the session first; without one the browser goes to the login page. */
export async function appLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/session");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  setCsrfToken(data.csrfToken);
  // The inbox only decorates the frame: a failed read shows an empty bell, never a broken page.
  // The Brands the person holds an assignment on, with their roles: they decide the QC link, the Brand card and the pages' reduced views.
  const [inbox, queue, brands] = await Promise.all([api.GET("/notifications"), api.GET("/work-queue"), api.GET("/brands")]);
  // The count on Persetujuan: packages on the open Brand waiting for this person's decision. Only a Brand Approver has any; a failed read shows none.
  const brandId = Number(params.brandId);
  const approver = brands.data?.brands.find((b) => b.id === brandId)?.roles.includes("brand_approver");
  const packages = approver ? await api.GET("/brands/{brandId}/publication-packages", { params: { path: { brandId } } }) : undefined;
  const approvalCount = packages?.data?.packages.filter((p) => p.approval?.canDecide && p.approval.state === "pending").length ?? 0;
  // The work queue is null when it could not be read: the Dashboard then says so instead of claiming there is nothing to do.
  return { ...data, inbox: inbox.data ?? { unread: 0, notifications: [] }, workQueue: queue.data?.items ?? null, brands: brands.data?.brands ?? [], approvalCount };
}

/** Pages for Agency staff only: anyone else gets the same answer as for a page that does not exist. */
export async function agencyStaffLoader() {
  const { data, response } = await api.GET("/session");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  if (!data.user.agencyRole) throw new Response(null, { status: 404 });
  return null;
}

export async function signOutAction() {
  const { error, response } = await api.DELETE("/session");
  if (error?.error === "connection_lost") throw new ConnectionError();
  // 401: the session had already ended. Anything else leaves it live, so say so instead of pretending.
  if (!response.ok && response.status !== 401) throw new Response(null, { status: response.status });
  setCsrfToken("");
  forgetAll();
  return redirect("/login");
}

export function AppLayout() {
  const { user, inbox, workQueue, brands, approvalCount } = useLoaderData<typeof appLoader>();
  const { revalidate } = useRevalidator();
  const matches = useMatches();
  // The address names the open Brand, so every page under one shows its menu, an error page included: its loader has no data, but the assignment list does.
  const brandId = Number(matches.at(-1)?.params.brandId);
  const brand =
    matches.map((m) => (m.loaderData as { brand?: { id: number; clientId: number; name: string } } | undefined)?.brand).find((b) => b?.id === brandId) ??
    brands.find((b) => b.id === brandId);
  // Only the Brand page loads for a person without a Brand Assignment (an Agency Admin administers every Brand); the library pages need one.
  const people = useRouteLoaderData<typeof brandLoader>("brand");
  const assigned = !people || people.members.some((m) => m.email === user.email);
  const lastBrand = useLastBrand(user.email, brand && { id: brand.id, assigned });
  const client = useRouteLoaderData<typeof clientLoader>("client");
  const crumbs = buildCrumbs(matches);
  const roleText = (id: number) => brands.find((b) => b.id === id)?.roles.map((r) => brandRoleLabel[r]).join(", ");
  return (
    <AppShell
      user={{ email: user.email, agencyRole: user.agencyRole, roleLabel: user.agencyRole ? roleLabel[user.agencyRole] : undefined, qcReviewer: brands.some((b) => b.roles.includes("qc_reviewer")) }}
      brand={
        brand
          ? {
              ...brand,
              clientName: client?.name,
              roleLabel: roleText(brand.id),
              selfAssign: people && !assigned ? (
                <AssignmentDialog
                  roles={people.invitableRoles.filter((r) => r !== "account_manager")}
                  brandName={brand.name}
                  action={`/clients/${brand.clientId}/brands/${brand.id}`}
                  self={{ email: user.email }}
                />
              ) : undefined,
            }
          : undefined
      }
      lastBrand={lastBrand && { ...lastBrand, roleLabel: roleText(lastBrand.id) }}
      qcCount={workQueue?.filter((i) => i.kind === "take_qc" || i.kind === "final_video_qc").reduce((n, i) => n + i.count, 0)}
      qcMore={workQueue?.some((i) => i.more)}
      approvalCount={approvalCount}
      crumbs={crumbs}
      notifications={
        <NotificationBell
          unread={inbox.unread}
          items={inbox.notifications.map((n) => {
            const variant = `/brands/${n.brandId}/campaigns/${n.campaignId}/storyboards/${n.adId}?variant=${n.variantId}`;
            const purge = n.kind === "purge_deadline";
            return {
              id: n.id,
              title: purge
                ? n.stage === "overdue"
                  ? `Video Version ${n.videoVersion} melewati Purge Deadline`
                  : `Video Version ${n.videoVersion} harus di-Purge dalam 2 hari`
                : `Shot ${n.shotPosition} mencapai batas generasi`,
              detail: `Variant ${n.variantPosition}, ${n.campaignName}, ${n.brandName}`,
              createdAt: n.createdAt,
              to: purge ? `${variant}&tab=video` : `${variant}#shot-${n.shotId}`,
              read: n.readAt != null,
            };
          })}
          onSelect={(n) => void api.POST("/notifications/{notificationId}/read", { params: { path: { notificationId: n.id } } }).then(() => revalidate())}
        />
      }
    >
      <title>{buildTitle(crumbs, brand?.name)}</title>
      <LeaveGuard />
      <Outlet />
    </AppShell>
  );
}
