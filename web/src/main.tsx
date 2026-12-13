import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, redirect } from "react-router";
import { RouterProvider } from "react-router/dom";

import type { CrumbHandle } from "@/lib/crumbs";
import { AppLayout, appLoader, signOutAction } from "@/routes/app-layout";
import { BrandPage, brandAction, brandLoader } from "@/routes/brand";
import { ClientPage, clientAction, clientLoader } from "@/routes/client";
import { ClientsPage, clientsAction, clientsLoader } from "@/routes/clients";
import { DashboardPage } from "@/routes/dashboard";
import { DesignSystemPage } from "@/design-system/showcase/showcase-page";
import { InvitationPage, invitationAction, invitationLoader } from "@/routes/invitation";
import { LoginPage, loginAction } from "@/routes/login";
import { PageError, RouteError } from "@/routes/route-error";
import { Spinner } from "@/design-system/ui/spinner";
import { followSystemTheme } from "@/lib/theme";
import "./index.css";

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
    HydrateFallback: () => (
      <div className="flex min-h-svh items-center justify-center">
        <Spinner />
      </div>
    ),
    children: [
      { index: true, loader: () => redirect("/clients") },
      { path: "dashboard", Component: DashboardPage, handle: { crumb: () => "Dashboard" } satisfies CrumbHandle, ErrorBoundary: PageError },
      { path: "design-system", Component: DesignSystemPage, handle: { crumb: () => "Design system" } satisfies CrumbHandle, ErrorBoundary: PageError },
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
    ],
  },
]);

followSystemTheme();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
