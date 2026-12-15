import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, redirect } from "react-router";
import { RouterProvider } from "react-router/dom";

import type { CrumbHandle } from "@/lib/crumbs";
import { AppLayout, agencyStaffLoader, appLoader, signOutAction } from "@/routes/app-layout";
import { BrandPage, brandAction, brandLoader } from "@/routes/brand";
import { ApprovalPage, approvalAction, approvalLoader } from "@/routes/approval";
import { ApprovalsPage, approvalsLoader } from "@/routes/approvals";
import { AuditPage, auditLoader } from "@/routes/audit";
import { OverviewPage, overviewLoader } from "@/routes/overview";
import { BrandSettingsPage, brandSettingsAction, brandSettingsLoader } from "@/routes/brand-settings";
import { BrandsPage, brandsLoader } from "@/routes/brands";
import { ClaimsPage, claimsAction, claimsLoader } from "@/routes/claims";
import { CampaignPage, campaignAction, campaignLoader } from "@/routes/campaign";
import { CampaignsPage, campaignsAction, campaignsLoader } from "@/routes/campaigns";
import { CharacterPage, characterAction, characterLoader } from "@/routes/character";
import { CharactersPage, charactersAction, charactersLoader } from "@/routes/characters";
import { ClientPage, clientAction, clientLoader } from "@/routes/client";
import { ClientsPage, clientsAction, clientsLoader } from "@/routes/clients";
import { DashboardPage, dashboardLoader } from "@/routes/dashboard";
import { AppShellSkeleton } from "@/design-system/components/app-shell-skeleton";
import { DesignSystemPage } from "@/design-system/showcase/showcase-page";
import { InvitationPage, invitationAction, invitationLoader } from "@/routes/invitation";
import { LoginPage, loginAction } from "@/routes/login";
import { PublicationPage, publicationAction, publicationLoader } from "@/routes/publication";
import { packageAction } from "@/routes/package-panel";
import { ProductsPage, productsAction, productsLoader } from "@/routes/products";
import { QCPage, qcAction, qcLoader } from "@/routes/qc";
import { StoryboardPage, createStoryboardAction, storyboardAction, storyboardLoader } from "@/routes/storyboard";
import { ScenesPage, scenesAction, scenesLoader } from "@/routes/scenes";
import { PageError, RouteError } from "@/routes/route-error";
import { SearchPage, searchLoader } from "@/routes/search";
import { SkuPage, skuAction, skuLoader } from "@/routes/sku";
import { selectTakeAction } from "@/routes/take-selection";
import { externalFinishAction } from "@/routes/final-video-qc";
import { retryAssemblyAction } from "@/routes/video-version";
import { UsageGrantsPage, grantsAction, grantsLoader } from "@/routes/usage-grants";
import { UsersPage, usersAction, usersLoader } from "@/routes/users";
import { VoicesPage, voicesAction, voicesLoader } from "@/routes/voices";
import { followSystemTheme } from "@/lib/theme";
import "./index.css";

/** The Brand's own page, as the parent crumb of a library page; the loader data names the Brand. */
const brandParent: NonNullable<CrumbHandle["parents"]> = (params, data) => {
  const brand = (data as { brand: { name: string } } | undefined)?.brand;
  return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
};

const router = createBrowserRouter([
  { path: "/login", Component: LoginPage, action: loginAction, ErrorBoundary: RouteError },
  { path: "/invitation", Component: InvitationPage, loader: invitationLoader, action: invitationAction, ErrorBoundary: RouteError },
  { path: "/logout", action: signOutAction, ErrorBoundary: RouteError },
  {
    id: "app",
    path: "/",
    Component: AppLayout,
    loader: appLoader,
    ErrorBoundary: RouteError,
    HydrateFallback: AppShellSkeleton,
    children: [
      { index: true, loader: () => redirect("/clients") },
      { path: "dashboard", Component: DashboardPage, loader: dashboardLoader, handle: { crumb: () => "Dashboard" } satisfies CrumbHandle, ErrorBoundary: PageError },
      { path: "design-system", Component: DesignSystemPage, loader: agencyStaffLoader, handle: { crumb: () => "Design system" } satisfies CrumbHandle, ErrorBoundary: PageError },
      {
        path: "brands",
        handle: { crumb: () => "Brand saya" } satisfies CrumbHandle,
        children: [
          { index: true, Component: BrandsPage, loader: brandsLoader, ErrorBoundary: PageError },
          {
            id: "overview",
            path: ":brandId",
            Component: OverviewPage,
            loader: overviewLoader,
            handle: { crumb: (data) => (data as { brand: { name: string } } | undefined)?.brand.name } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "products",
            path: ":brandId/products",
            Component: ProductsPage,
            loader: productsLoader,
            action: productsAction,
            handle: { crumb: () => "Product", parents: brandParent } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "scenes",
            path: ":brandId/scenes",
            Component: ScenesPage,
            loader: scenesLoader,
            action: scenesAction,
            handle: {
              crumb: () => "Scene",
              parents: (params, data) => {
                const brand = (data as { brand: { name: string } } | undefined)?.brand;
                return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
              },
            } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "settings",
            path: ":brandId/settings",
            Component: BrandSettingsPage,
            loader: brandSettingsLoader,
            action: brandSettingsAction,
            handle: {
              crumb: () => "Pengaturan Brand",
              parents: (params, data) => {
                const brand = (data as { brand: { name: string } } | undefined)?.brand;
                return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
              },
            } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "campaigns",
            path: ":brandId/campaigns",
            Component: CampaignsPage,
            loader: campaignsLoader,
            action: campaignsAction,
            handle: { crumb: () => "Campaign", parents: brandParent } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "campaign",
            path: ":brandId/campaigns/:campaignId",
            Component: CampaignPage,
            loader: campaignLoader,
            action: campaignAction,
            handle: {
              crumb: (data) => (data as { campaign: { name: string } } | undefined)?.campaign.name,
              parents: (params, data) => [
                ...brandParent(params, data),
                { to: `/brands/${params.brandId}/campaigns`, label: "Campaign" },
              ],
            } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "storyboard",
            path: ":brandId/campaigns/:campaignId/storyboards/:adId",
            Component: StoryboardPage,
            loader: storyboardLoader,
            action: storyboardAction,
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
            ErrorBoundary: PageError,
          },
          {
            // No page of its own: "Pilih" on a Take of a Shot puts the choice here.
            path: ":brandId/shots/:shotId/selected-take",
            action: selectTakeAction,
            ErrorBoundary: PageError,
          },
          {
            // No page of its own: "Rakit ulang" on a failed assembly puts the request here.
            path: ":brandId/storyboard-versions/:versionId/assembly-retries",
            action: retryAssemblyAction,
            ErrorBoundary: PageError,
          },
          {
            // No page of its own: "Unggah External Finish" puts the upload here.
            path: ":brandId/storyboard-versions/:versionId/external-finishes",
            action: externalFinishAction,
            ErrorBoundary: PageError,
          },
          {
            // No page of its own: "Buat storyboard" posts here and is sent on to the new storyboard.
            path: ":brandId/campaigns/:campaignId/storyboards",
            loader: ({ params }) => redirect(`/brands/${params.brandId}/campaigns/${params.campaignId}`),
            action: createStoryboardAction,
            ErrorBoundary: PageError,
          },
          {
            id: "approvals",
            path: ":brandId/approvals",
            Component: ApprovalsPage,
            loader: approvalsLoader,
            handle: { crumb: () => "Persetujuan", parents: brandParent } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "approval",
            path: ":brandId/approvals/:packageId",
            Component: ApprovalPage,
            loader: approvalLoader,
            action: approvalAction,
            handle: {
              crumb: (data) => (data as { variant: { coreMessage: string } } | undefined)?.variant.coreMessage,
              // The package answers with its Brand, like every page that sits under one.
              parents: (params, data) => [
                ...brandParent(params, data),
                { to: `/brands/${params.brandId}/approvals`, label: "Persetujuan" },
              ],
            } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "publication",
            path: ":brandId/publication",
            Component: PublicationPage,
            loader: publicationLoader,
            action: publicationAction,
            handle: { crumb: () => "Publikasi", parents: brandParent } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            // No page of its own: "Simpan", "Ajukan" and "Draf caption dengan AI" on a Publication Package put the request here.
            path: ":brandId/publication-packages/:packageId",
            action: packageAction,
            ErrorBoundary: PageError,
          },
          {
            id: "characters",
            path: ":brandId/characters",
            Component: CharactersPage,
            loader: charactersLoader,
            action: charactersAction,
            handle: { crumb: () => "Character", parents: brandParent } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "character",
            path: ":brandId/characters/:characterId",
            Component: CharacterPage,
            loader: characterLoader,
            action: characterAction,
            handle: {
              crumb: (data) => (data as { character: { name: string } } | undefined)?.character.name,
              parents: (params, data) => [
                ...brandParent(params, data),
                { to: `/brands/${params.brandId}/characters`, label: "Character" },
              ],
            } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "voices",
            path: ":brandId/voices",
            Component: VoicesPage,
            loader: voicesLoader,
            action: voicesAction,
            handle: { crumb: () => "Voice", parents: brandParent } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "sku",
            path: ":brandId/skus/:skuId",
            Component: SkuPage,
            loader: skuLoader,
            action: skuAction,
            handle: {
              crumb: (data) => (data as { sku: { name: string } } | undefined)?.sku.name,
              parents: (params, data) => [...brandParent(params, data), { to: `/brands/${params.brandId}/products`, label: "Product" }],
            } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "claims",
            path: ":brandId/claims",
            Component: ClaimsPage,
            loader: claimsLoader,
            action: claimsAction,
            handle: {
              crumb: () => "Approved Claim",
              parents: (params, data) => {
                const brand = (data as { brand: { name: string } } | undefined)?.brand;
                return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
              },
            } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
          {
            id: "usage-grants",
            path: ":brandId/usage-grants",
            Component: UsageGrantsPage,
            loader: grantsLoader,
            action: grantsAction,
            handle: {
              crumb: () => "Usage Grant",
              parents: (params, data) => {
                const brand = (data as { brand: { name: string } } | undefined)?.brand;
                return brand ? [{ to: `/brands/${params.brandId}`, label: brand.name }] : [];
              },
            } satisfies CrumbHandle,
            ErrorBoundary: PageError,
          },
        ],
      },
      { path: "search", Component: SearchPage, loader: searchLoader, handle: { crumb: () => "Cari" } satisfies CrumbHandle, ErrorBoundary: PageError },
      { path: "qc", Component: QCPage, loader: qcLoader, action: qcAction, handle: { crumb: () => "Antrean QC" } satisfies CrumbHandle, ErrorBoundary: PageError },
      { path: "audit", Component: AuditPage, loader: auditLoader, handle: { crumb: () => "Jejak audit" } satisfies CrumbHandle, ErrorBoundary: PageError },
      { path: "users", Component: UsersPage, loader: usersLoader, action: usersAction, handle: { crumb: () => "Pengguna" } satisfies CrumbHandle, ErrorBoundary: PageError },
      {
        path: "clients",
        handle: { crumb: () => "Client" } satisfies CrumbHandle,
        children: [
          { index: true, Component: ClientsPage, loader: clientsLoader, action: clientsAction, ErrorBoundary: PageError },
          {
            // The Client loads once for its page and for the Brand pages below it (breadcrumb, back link, sidebar).
            id: "client",
            path: ":clientId",
            loader: clientLoader,
            handle: { crumb: (client) => (client as { name: string } | undefined)?.name } satisfies CrumbHandle,
            ErrorBoundary: PageError,
            children: [
              { index: true, Component: ClientPage, action: clientAction, ErrorBoundary: PageError },
              {
                id: "brand",
                path: "brands/:brandId",
                Component: BrandPage,
                loader: brandLoader,
                action: brandAction,
                handle: { crumb: (members) => (members as { brand: { name: string } } | undefined)?.brand.name } satisfies CrumbHandle,
                ErrorBoundary: PageError,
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
        ErrorBoundary: PageError,
      },
    ],
  },
]);

followSystemTheme();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
