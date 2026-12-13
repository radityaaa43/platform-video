import { useEffect } from "react";
import { LayoutDashboardIcon, LogOutIcon, MoonIcon, SunIcon, UsersIcon } from "lucide-react";
import { Form, Link, NavLink, Outlet, redirect, useLoaderData, useLocation, useMatch, useMatches, useRouteLoaderData } from "react-router";

import { api, setCsrfToken } from "@/api/client";
import { Monogram } from "@/components/monogram";
import { StudioMark } from "@/components/studio-mark";
import { Button } from "@/components/ui/button";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import { toggleTheme, useTheme } from "@/lib/theme";
import { useToast } from "@/lib/toast";
import { roleLabel } from "@/messages";
import type { clientLoader } from "@/routes/client";

/** Every signed-in page loads the session first; without one the browser goes to the login page. */
export async function appLoader() {
  const { data, response } = await api.GET("/session");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  setCsrfToken(data.csrfToken);
  return data;
}

export async function signOutAction() {
  const { response } = await api.DELETE("/session");
  // 401: the session had already ended. Anything else leaves it live, so say so instead of pretending.
  if (!response.ok && response.status !== 401) throw new Response(null, { status: response.status });
  setCsrfToken("");
  return redirect("/login");
}

/** A route that wants a place in the breadcrumb sets `handle: { crumb }`; the nearest ancestors come first. */
export type CrumbHandle = { crumb: (data: unknown) => string | undefined };

function Breadcrumbs() {
  const crumbs = useMatches().flatMap((m) => {
    const label = (m.handle as CrumbHandle | undefined)?.crumb(m.loaderData); // no label while its loader has failed
    return label ? [{ to: m.pathname, label }] : [];
  });
  return (
    <nav aria-label="Breadcrumb" className="min-w-0">
      <ol className="flex items-center gap-1.5 text-[0.84rem]">
        {crumbs.map((c, i) => {
          const last = i === crumbs.length - 1;
          return (
            <li key={c.to} className={`flex min-w-0 items-center gap-1.5 ${last ? "" : "max-md:hidden"}`}>
              {i > 0 ? <span aria-hidden="true" className="text-muted-foreground max-md:hidden">/</span> : null}
              {last ? (
                <span aria-current="page" className="truncate font-semibold">
                  {c.label}
                </span>
              ) : (
                <Link to={c.to} className="rounded-sm text-muted-foreground hover:text-foreground">
                  {c.label}
                </Link>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}

/** The phone navigation is a sheet over the page; going to a page closes it. */
function CloseNavOnNavigate() {
  const { pathname } = useLocation();
  const { setOpenMobile } = useSidebar();
  useEffect(() => setOpenMobile(false), [pathname, setOpenMobile]);
  return null;
}

export function AppLayout() {
  const { user } = useLoaderData<typeof appLoader>();
  const onDashboard = useMatch("/dashboard") !== null;
  const onClients = useMatch("/clients/*") !== null;
  const dark = useTheme() === "dark";
  const saved = useToast();
  const brand = (useMatches().find((m) => m.id === "brand")?.loaderData as { brand: { id: number; name: string } } | undefined)?.brand;
  const client = useRouteLoaderData<typeof clientLoader>("client");
  return (
    <SidebarProvider className="h-svh overflow-hidden">
      <a
        href="#main"
        className="fixed top-3 left-3 z-[100] -translate-y-20 rounded-lg bg-primary px-3.5 py-2 text-sm font-semibold text-primary-foreground focus:translate-y-0"
      >
        Langsung ke konten
      </a>
      <CloseNavOnNavigate />
      <Sidebar variant="inset">
        <SidebarHeader>
          <Link to="/dashboard" className="rounded-md px-1.5 py-1" aria-label="Studio, ke Dashboard">
            <StudioMark />
          </Link>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupContent>
              <nav aria-label="Navigasi utama">
                <SidebarMenu>
                  <SidebarMenuItem>
                    <SidebarMenuButton isActive={onDashboard} render={<NavLink to="/dashboard" />}>
                      <LayoutDashboardIcon />
                      Dashboard
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                  <SidebarMenuItem>
                    <SidebarMenuButton isActive={onClients} render={<NavLink to="/clients" />}>
                      <UsersIcon />
                      Client
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                </SidebarMenu>
              </nav>
            </SidebarGroupContent>
          </SidebarGroup>
          {/* Brand switcher: shows the open Brand; Brand pages add its menu here. */}
          <section aria-labelledby="brand-scope" className="mx-2 mt-2 flex flex-col gap-1.5 border-t pt-3">
            <p id="brand-scope" className="px-1 text-xs text-muted-foreground">
              {brand ? "Brand" : "Brand terakhir dibuka"}
            </p>
            {brand ? (
              <div className="flex items-center gap-2.5 rounded-lg border bg-card p-1.5">
                <Monogram id={brand.id} name={brand.name} className="size-8 rounded-md text-xs" />
                <span className="flex min-w-0 flex-col">
                  <span className="truncate text-[0.8125rem] font-semibold">{brand.name}</span>
                  <span className="truncate text-xs text-muted-foreground">{client?.name}</span>
                </span>
              </div>
            ) : (
              <p className="px-1 text-meta text-muted-foreground">Brand yang dibuka tampil di sini.</p>
            )}
          </section>
        </SidebarContent>
        <SidebarFooter className="gap-2">
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton onClick={toggleTheme}>
                {dark ? <SunIcon /> : <MoonIcon />}
                {dark ? "Mode terang" : "Mode gelap"}
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
          <div className="flex items-center gap-2.5 rounded-[0.625rem] border p-2">
            <span
              aria-hidden="true"
              className="flex size-8 shrink-0 items-center justify-center rounded-full border border-border-strong bg-muted text-[0.72rem] font-bold"
            >
              {user.email.slice(0, 2).toUpperCase()}
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="truncate text-[0.8125rem] font-semibold">{user.email}</span>
              {user.agencyRole ? <span className="text-xs text-muted-foreground">{roleLabel[user.agencyRole]}</span> : null}
            </span>
          </div>
          <Form method="post" action="/logout">
            <Button type="submit" variant="ghost" className="w-full justify-start max-md:h-11">
              <LogOutIcon aria-hidden="true" />
              Keluar
            </Button>
          </Form>
        </SidebarFooter>
      </Sidebar>
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 shrink-0 items-center gap-2 px-2 md:px-4">
          <SidebarTrigger className="size-11 md:hidden" />
          <Breadcrumbs />
        </header>
        <main
          id="main"
          tabIndex={-1}
          className="flex-1 overflow-auto border bg-background focus-visible:outline-none max-md:rounded-t-xl max-md:border-b-0 md:mr-2 md:mb-2 md:rounded-xl"
        >
          <div className="mx-auto flex w-full max-w-[85rem] flex-col gap-6 px-4 py-6 md:px-8 md:py-8">
            <Outlet />
          </div>
        </main>
      </div>
      <div role="status" className="pointer-events-none fixed bottom-6 left-1/2 z-[60] -translate-x-1/2">
        {saved ? (
          <span className="block max-w-[calc(100vw-1.5rem)] rounded-[0.625rem] bg-foreground px-4 py-2.5 text-[0.84rem] font-semibold text-background shadow-overlay">{saved}</span>
        ) : null}
      </div>
    </SidebarProvider>
  );
}
