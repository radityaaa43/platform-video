import "@fontsource-variable/inter";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, redirect } from "react-router";
import { RouterProvider } from "react-router/dom";

import { AppLayout, appLoader, signOutAction } from "@/routes/app-layout";
import { ClientsPage, clientsLoader } from "@/routes/clients";
import { InvitationPage, invitationAction, invitationLoader } from "@/routes/invitation";
import { LoginPage, loginAction } from "@/routes/login";
import { RouteError } from "@/routes/route-error";
import "./index.css";

const router = createBrowserRouter([
  { path: "/login", Component: LoginPage, action: loginAction, ErrorBoundary: RouteError },
  { path: "/invitation", Component: InvitationPage, loader: invitationLoader, action: invitationAction, ErrorBoundary: RouteError },
  { path: "/logout", action: signOutAction },
  {
    path: "/",
    Component: AppLayout,
    loader: appLoader,
    ErrorBoundary: RouteError,
    children: [
      { index: true, loader: () => redirect("/clients") },
      { path: "clients", Component: ClientsPage, loader: clientsLoader },
    ],
  },
]);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
