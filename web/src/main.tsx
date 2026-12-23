import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, redirect, type DataRouter } from "react-router";
import { RouterProvider } from "react-router/dom";

import type { CrumbHandle } from "@/lib/crumbs";
import { AppLayout, agencyStaffLoader, appLoader, signOutAction } from "@/routes/app-layout";
import { AppShellSkeleton } from "@/design-system/components/app-shell-skeleton";
import { PageError, RouteError } from "@/routes/route-error";
import { pageLoads } from "@/lib/page-loads";
import { askToSignIn } from "@/lib/sign-in";
import { followSystemTheme } from "@/lib/theme";
import "./index.css";

/** The Brand's own page, as the parent crumb of a library page; the loader data names the Brand. */
const brandParent: NonNullable<CrumbHandle["parents"]> = (params, data) => {
  const brand = (data as { brand: { name: string } } | undefined)?.brand;
  return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
};

const router: DataRouter = createBrowserRouter([
  { path: "/login", lazy: () => import("@/routes/login").then((m) => ({ Component: m.LoginPage, action: m.loginAction })), ErrorBoundary: RouteError },
  { path: "/invitation", lazy: () => import("@/routes/invitation").then((m) => ({ Component: m.InvitationPage, loader: m.invitationLoader, action: m.invitationAction })), ErrorBoundary: RouteError },
  { path: "/logout", action: signOutAction, ErrorBoundary: RouteError },
  {
    id: "app",
    path: "/",
    Component: AppLayout,
    middleware: [askToSignIn(() => router)],
    loader: appLoader,
    ErrorBoundary: RouteError,
    HydrateFallback: AppShellSkeleton,
    // One boundary for every page, on a route that is not lazy: React Router renders nothing for an error whose own route failed to load.
    children: [{ ErrorBoundary: PageError, children: [
      { index: true, loader: () => redirect("/dashboard") },
      { path: "dashboard", lazy: () => import("@/routes/dashboard").then((m) => ({ Component: m.DashboardPage, loader: m.dashboardLoader })), handle: { crumb: () => "Dashboard" } satisfies CrumbHandle },
      {
        path: "dashboard/deliverables",
        lazy: () => import("@/routes/dashboard-records").then((m) => ({ Component: m.DeliverablesPage, loader: m.deliverablesLoader })),
        handle: { crumb: () => "Deliverable disetujui", parents: () => [{ to: "/dashboard", label: "Dashboard" }] } satisfies CrumbHandle,
      },
      {
        path: "dashboard/posts",
        lazy: () => import("@/routes/dashboard-records").then((m) => ({ Component: m.PostsPage, loader: m.postsLoader })),
        handle: { crumb: () => "Post tayang", parents: () => [{ to: "/dashboard", label: "Dashboard" }] } satisfies CrumbHandle,
      },
      { path: "design-system", lazy: () => import("@/design-system/showcase/showcase-page").then((m) => ({ Component: m.DesignSystemPage })), loader: agencyStaffLoader, handle: { crumb: () => "Design system" } satisfies CrumbHandle },
      {
        path: "brands",
        handle: { crumb: () => "Brand saya" } satisfies CrumbHandle,
        children: [
          { index: true, lazy: () => import("@/routes/brands").then((m) => ({ Component: m.BrandsPage, loader: m.brandsLoader })) },
          {
            id: "overview",
            path: ":brandId",
            lazy: () => import("@/routes/overview").then((m) => ({ Component: m.OverviewPage, loader: m.overviewLoader })),
            handle: { crumb: (data) => (data as { brand: { name: string } } | undefined)?.brand.name } satisfies CrumbHandle,
          },
          {
            id: "products",
            path: ":brandId/products",
            lazy: () => import("@/routes/products").then((m) => ({ Component: m.ProductsPage, loader: m.productsLoader, action: m.productsAction })),
            handle: { crumb: () => "Product", parents: brandParent } satisfies CrumbHandle,
          },
          {
            id: "scenes",
            path: ":brandId/scenes",
            lazy: () => import("@/routes/scenes").then((m) => ({ Component: m.ScenesPage, loader: m.scenesLoader, action: m.scenesAction })),
            handle: {
              crumb: () => "Scene",
              parents: (params, data) => {
                const brand = (data as { brand: { name: string } } | undefined)?.brand;
                return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
              },
            } satisfies CrumbHandle,
          },
          {
            id: "settings",
            path: ":brandId/settings",
            lazy: () => import("@/routes/brand-settings").then((m) => ({ Component: m.BrandSettingsPage, loader: m.brandSettingsLoader, action: m.brandSettingsAction })),
            handle: {
              crumb: () => "Pengaturan Brand",
              parents: (params, data) => {
                const brand = (data as { brand: { name: string } } | undefined)?.brand;
                return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
              },
            } satisfies CrumbHandle,
          },
          {
            id: "campaigns",
            path: ":brandId/campaigns",
            lazy: () => import("@/routes/campaigns").then((m) => ({ Component: m.CampaignsPage, loader: m.campaignsLoader, action: m.campaignsAction })),
            handle: { crumb: () => "Campaign", parents: brandParent } satisfies CrumbHandle,
          },
          {
            id: "campaign",
            path: ":brandId/campaigns/:campaignId",
            lazy: () => import("@/routes/campaign").then((m) => ({ Component: m.CampaignPage, loader: m.campaignLoader, action: m.campaignAction })),
            handle: {
              crumb: (data) => (data as { campaign: { name: string } } | undefined)?.campaign.name,
              parents: (params, data) => [
                ...brandParent(params, data),
                { to: `/brands/${params.brandId}/campaigns`, label: "Campaign" },
              ],
            } satisfies CrumbHandle,
          },
          {
            id: "storyboard",
            path: ":brandId/campaigns/:campaignId/storyboards/:adId",
            lazy: () => import("@/routes/storyboard").then((m) => ({ Component: m.StoryboardPage, loader: m.storyboardLoader, action: m.storyboardAction })),
            handle: {
              crumb: (data) => (data as { ad: { coreMessage: string } } | undefined)?.ad.coreMessage,
              parents: (params, data) => {
                const d = data as { brand: { name: string }; campaign: { name: string } } | undefined;
                return d
                  ? [
                      { to: `/brands/${params.brandId}`, label: d.brand.name },
                      { to: `/brands/${params.brandId}/campaigns`, label: "Campaign" },
                      { to: `/brands/${params.brandId}/campaigns/${params.campaignId}`, label: d.campaign.name },
                    ]
                  : [];
              },
            } satisfies CrumbHandle,
          },
          {
            // No page of its own: "Pilih" on a Take of a Shot puts the choice here.
            path: ":brandId/shots/:shotId/selected-take",
            lazy: () => import("@/routes/take-selection").then((m) => ({ action: m.selectTakeAction })),
          },
          {
            // No page of its own: "Rakit ulang" on a failed assembly puts the request here.
            path: ":brandId/storyboard-versions/:versionId/assembly-retries",
            lazy: () => import("@/routes/video-version").then((m) => ({ action: m.retryAssemblyAction })),
          },
          {
            // No page of its own: "Purge" on a Video Version loads its preview here and posts the confirmation.
            path: ":brandId/video-versions/:videoVersionId/purge",
            lazy: () => import("@/routes/purge").then((m) => ({ loader: m.purgePreviewLoader, action: m.purgeVideoVersionAction })),
          },
          {
            // No page of its own: "Purge Brand" on the Brand settings loads its preview here and posts the confirmation.
            path: ":brandId/purge",
            lazy: () => import("@/routes/purge").then((m) => ({ loader: m.purgeBrandPreviewLoader, action: m.purgeBrandAction })),
          },
          {
            // No page of its own: "Unggah External Finish" puts the upload here.
            path: ":brandId/storyboard-versions/:versionId/external-finishes",
            lazy: () => import("@/routes/final-video-qc").then((m) => ({ action: m.externalFinishAction })),
          },
          {
            // No page of its own: "Buat storyboard" posts here and is sent on to the new storyboard.
            path: ":brandId/campaigns/:campaignId/storyboards",
            loader: ({ params }) => redirect(`/brands/${params.brandId}/campaigns/${params.campaignId}`),
            lazy: () => import("@/routes/storyboard-form").then((m) => ({ action: m.createStoryboardAction })),
          },
          {
            id: "approvals",
            path: ":brandId/approvals",
            lazy: () => import("@/routes/approvals").then((m) => ({ Component: m.ApprovalsPage, loader: m.approvalsLoader })),
            handle: { crumb: () => "Persetujuan", parents: brandParent } satisfies CrumbHandle,
          },
          {
            id: "approval",
            path: ":brandId/approvals/:packageId",
            lazy: () => import("@/routes/approval").then((m) => ({ Component: m.ApprovalPage, loader: m.approvalLoader, action: m.approvalAction })),
            handle: {
              crumb: (data) => (data as { variant: { coreMessage: string } } | undefined)?.variant.coreMessage,
              // The package answers with its Brand, like every page that sits under one.
              parents: (params, data) => [
                ...brandParent(params, data),
                { to: `/brands/${params.brandId}/approvals`, label: "Persetujuan" },
              ],
            } satisfies CrumbHandle,
          },
          {
            id: "publication",
            path: ":brandId/publication",
            lazy: () => import("@/routes/publication").then((m) => ({ Component: m.PublicationPage, loader: m.publicationLoader, action: m.publicationAction })),
            handle: { crumb: () => "Publikasi", parents: brandParent } satisfies CrumbHandle,
          },
          {
            id: "performance-report",
            path: ":brandId/performance-report",
            lazy: () => import("@/routes/performance-report").then((m) => ({ Component: m.PerformanceReportPage, loader: m.performanceReportLoader })),
            handle: { crumb: () => "Performance Report", parents: brandParent } satisfies CrumbHandle,
          },
          {
            id: "post",
            path: ":brandId/posts/:postId",
            lazy: () => import("@/routes/post").then((m) => ({ Component: m.PostPage, loader: m.postLoader, action: m.postAction })),
            handle: {
              crumb: (data) => (data as { post: { variant: { coreMessage: string } } } | undefined)?.post.variant.coreMessage,
              parents: (params, data) => [...brandParent(params, data), { to: `/brands/${params.brandId}/publication`, label: "Publikasi" }],
            } satisfies CrumbHandle,
          },
          {
            // No page of its own: "Simpan", "Ajukan" and "Draf caption dengan AI" on a Publication Package put the request here.
            path: ":brandId/publication-packages/:packageId",
            lazy: () => import("@/routes/package-panel").then((m) => ({ action: m.packageAction })),
          },
          {
            id: "characters",
            path: ":brandId/characters",
            lazy: () => import("@/routes/characters").then((m) => ({ Component: m.CharactersPage, loader: m.charactersLoader, action: m.charactersAction })),
            handle: { crumb: () => "Character", parents: brandParent } satisfies CrumbHandle,
          },
          {
            id: "character",
            path: ":brandId/characters/:characterId",
            lazy: () => import("@/routes/character").then((m) => ({ Component: m.CharacterPage, loader: m.characterLoader, action: m.characterAction })),
            handle: {
              crumb: (data) => (data as { character: { name: string } } | undefined)?.character.name,
              parents: (params, data) => [
                ...brandParent(params, data),
                { to: `/brands/${params.brandId}/characters`, label: "Character" },
              ],
            } satisfies CrumbHandle,
          },
          {
            id: "voices",
            path: ":brandId/voices",
            lazy: () => import("@/routes/voices").then((m) => ({ Component: m.VoicesPage, loader: m.voicesLoader, action: m.voicesAction })),
            handle: { crumb: () => "Voice", parents: brandParent } satisfies CrumbHandle,
          },
          {
            id: "sku",
            path: ":brandId/skus/:skuId",
            lazy: () => import("@/routes/sku").then((m) => ({ Component: m.SkuPage, loader: m.skuLoader, action: m.skuAction })),
            handle: {
              crumb: (data) => (data as { sku: { name: string } } | undefined)?.sku.name,
              parents: (params, data) => [...brandParent(params, data), { to: `/brands/${params.brandId}/products`, label: "Product" }],
            } satisfies CrumbHandle,
          },
          {
            id: "claims",
            path: ":brandId/claims",
            lazy: () => import("@/routes/claims").then((m) => ({ Component: m.ClaimsPage, loader: m.claimsLoader, action: m.claimsAction })),
            handle: {
              crumb: () => "Klaim yang disetujui",
              parents: (params, data) => {
                const brand = (data as { brand: { name: string } } | undefined)?.brand;
                return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
              },
            } satisfies CrumbHandle,
          },
          {
            id: "usage-grants",
            path: ":brandId/usage-grants",
            lazy: () => import("@/routes/usage-grants").then((m) => ({ Component: m.UsageGrantsPage, loader: m.grantsLoader, action: m.grantsAction })),
            handle: {
              crumb: () => "Izin pakai",
              parents: (params, data) => {
                const brand = (data as { brand: { name: string } } | undefined)?.brand;
                return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
              },
            } satisfies CrumbHandle,
          },
        ],
      },
      {
        path: "agency",
        loader: agencyStaffLoader, // the roles that hold ManageAgencyLibrary
        // No data means refused: the breadcrumb and title then name nothing, as for an unknown address.
        handle: { crumb: (data) => (data === undefined ? undefined : "Library Agency") } satisfies CrumbHandle,
        children: [
          { index: true, loader: () => redirect("/agency/voices") },
          {
            path: "voices",
            lazy: () => import("@/routes/voices").then((m) => ({ Component: m.VoicesPage, loader: m.voicesLoader, action: m.voicesAction })),
            handle: { crumb: (data) => (data === undefined ? undefined : "Voice") } satisfies CrumbHandle,
          },
          {
            path: "characters",
            lazy: () => import("@/routes/characters").then((m) => ({ Component: m.CharactersPage, loader: m.charactersLoader, action: m.charactersAction })),
            handle: { crumb: (data) => (data === undefined ? undefined : "Character") } satisfies CrumbHandle,
          },
          {
            path: "characters/:characterId",
            lazy: () => import("@/routes/character").then((m) => ({ Component: m.CharacterPage, loader: m.characterLoader, action: m.characterAction })),
            handle: {
              crumb: (data) => (data as { character: { name: string } } | undefined)?.character.name,
              parents: () => [{ to: "/agency/characters", label: "Character" }],
            } satisfies CrumbHandle,
          },
        ],
      },
      { path: "search", lazy: () => import("@/routes/search").then((m) => ({ Component: m.SearchPage, loader: m.searchLoader })), handle: { crumb: () => "Cari" } satisfies CrumbHandle },
      { path: "qc", lazy: () => import("@/routes/qc").then((m) => ({ Component: m.QCPage, loader: m.qcLoader, action: m.qcAction })), handle: { crumb: () => "Antrean QC" } satisfies CrumbHandle },
      { path: "audit", lazy: () => import("@/routes/audit").then((m) => ({ Component: m.AuditPage, loader: m.auditLoader })), handle: { crumb: () => "Jejak audit" } satisfies CrumbHandle },
      { path: "purge-ready", lazy: () => import("@/routes/purge-ready").then((m) => ({ Component: m.PurgeReadyPage, loader: m.purgeReadyLoader })), handle: { crumb: () => "Siap dihapus permanen" } satisfies CrumbHandle },
      { path: "users", lazy: () => import("@/routes/users").then((m) => ({ Component: m.UsersPage, loader: m.usersLoader, action: m.usersAction })), handle: { crumb: () => "Pengguna" } satisfies CrumbHandle },
      {
        path: "clients",
        handle: { crumb: () => "Client" } satisfies CrumbHandle,
        children: [
          { index: true, lazy: () => import("@/routes/clients").then((m) => ({ Component: m.ClientsPage, loader: m.clientsLoader, action: m.clientsAction })) },
          {
            // The Client loads once for its page and for the Brand pages below it (breadcrumb, back link, sidebar).
            id: "client",
            path: ":clientId",
            lazy: () => import("@/routes/client").then((m) => ({ loader: m.clientLoader })),
            handle: { crumb: (client) => (client as { name: string } | undefined)?.name } satisfies CrumbHandle,
            children: [
              { index: true, lazy: () => import("@/routes/client").then((m) => ({ Component: m.ClientPage, action: m.clientAction })) },
              {
                id: "brand",
                path: "brands/:brandId",
                lazy: () => import("@/routes/brand").then((m) => ({ Component: m.BrandPage, loader: m.brandLoader, action: m.brandAction })),
                handle: { crumb: (members) => (members as { brand: { name: string } } | undefined)?.brand.name } satisfies CrumbHandle,
              },
            ],
          },
        ],
      },
      // An address that matches nothing is still answered inside the shell, once the session is known (a signed-out visit goes to the login page).
      {
        path: "*",
        loader: () => {
          throw new Response(null, { status: 404 });
        },
      },
    ] }],
  },
], { dataStrategy: pageLoads(() => router.state) });

followSystemTheme();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
