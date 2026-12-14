import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, redirect } from "react-router";
import { RouterProvider } from "react-router/dom";

import { AuditPage, auditLoader } from "@/routes/audit";
import { AppLayout, appLoader, signOutAction } from "@/routes/app-layout";
import { BrandPage, brandAction, brandLoader } from "@/routes/brand";
import { BrandsPage, brandsLoader } from "@/routes/brands";
import { ClientPage, clientAction, clientLoader } from "@/routes/client";
import { ClientsPage, clientsAction, clientsLoader } from "@/routes/clients";
import { InvitationPage, invitationAction, invitationLoader } from "@/routes/invitation";
import { LoginPage, loginAction } from "@/routes/login";
import { ProductsPage, productsAction, productsLoader } from "@/routes/products";
import { PageError, RouteError } from "@/routes/route-error";
import { UsersPage, usersAction, usersLoader } from "@/routes/users";
import { SkuPage, skuAction, skuLoader } from "@/routes/sku";
import { Spinner } from "@/components/ui/spinner";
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
      { path: "clients", Component: ClientsPage, loader: clientsLoader, action: clientsAction, ErrorBoundary: PageError },
      { path: "clients/:clientId", Component: ClientPage, loader: clientLoader, action: clientAction, ErrorBoundary: PageError },
      { path: "clients/:clientId/brands/:brandId", Component: BrandPage, loader: brandLoader, action: brandAction, ErrorBoundary: PageError },
      { path: "brands", Component: BrandsPage, loader: brandsLoader, ErrorBoundary: PageError },
      { path: "brands/:brandId/products", Component: ProductsPage, loader: productsLoader, action: productsAction, ErrorBoundary: PageError },
      { path: "users", Component: UsersPage, loader: usersLoader, action: usersAction, ErrorBoundary: PageError },
      { path: "brands/:brandId/skus/:skuId", Component: SkuPage, loader: skuLoader, action: skuAction, ErrorBoundary: PageError },
      { path: "audit", Component: AuditPage, loader: auditLoader, ErrorBoundary: PageError },
    ],
  },
]);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
