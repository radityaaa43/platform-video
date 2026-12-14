import { useEffect } from "react";
import { BoxesIcon, ImageIcon, LayoutDashboardIcon, LogOutIcon, PackageIcon, ScrollTextIcon, SearchIcon, UserCogIcon, UsersIcon } from "lucide-react";
import { Form, Link, NavLink, useLocation, useMatch } from "react-router";

import { Breadcrumbs } from "@/design-system/components/breadcrumbs";
import { Monogram } from "@/design-system/components/monogram";
import { StudioMark } from "@/design-system/components/studio-mark";
import { ThemeToggle } from "@/design-system/components/theme-toggle";
import { Toaster } from "@/design-system/ui/sonner";
import { Button } from "@/design-system/ui/button";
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
} from "@/design-system/ui/sidebar";
import type { Crumb } from "@/lib/crumbs";

type Props = {
  /** `agencyRole` decides which navigation entries show: Client for Agency staff, Pengguna for the Agency Admin. */
  user: { email: string; roleLabel?: string; agencyRole?: string | null };
  /** The open Brand and its Client, when a Brand page is showing. */
  brand?: { id: number; name: string; clientName?: string };
  crumbs: Crumb[];
  children: React.ReactNode;
};

/** The phone navigation is a sheet over the page; going to a page closes it. */
function CloseNavOnNavigate() {
  const { pathname } = useLocation();
  const { setOpenMobile } = useSidebar();
  useEffect(() => setOpenMobile(false), [pathname, setOpenMobile]);
  return null;
}

/** The signed-in frame: skip link, sidebar (navigation, Brand scope, theme, user), top bar with breadcrumb, and the working panel. */
export function AppShell({ user, brand, crumbs, children }: Props) {
  const onDashboard = useMatch("/dashboard") !== null;
  const onClients = useMatch("/clients/*") !== null;
  const onBrands = useMatch("/brands/*") !== null;
  const onSearch = useMatch("/search") !== null;
  const onUsers = useMatch("/users") !== null;
  const onAudit = useMatch("/audit") !== null;
  const onProducts = useMatch("/brands/:brandId/products") !== null;
  const onSku = useMatch("/brands/:brandId/skus/*") !== null;
  const onScenes = useMatch("/brands/:brandId/scenes") !== null;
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
                  {user.agencyRole ? (
                    <SidebarMenuItem>
                      <SidebarMenuButton isActive={onClients} render={<NavLink to="/clients" />}>
                        <UsersIcon />
                        Client
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  ) : null}
                  <SidebarMenuItem>
                    <SidebarMenuButton isActive={onBrands} render={<NavLink to="/brands" />}>
                      <PackageIcon />
                      Brand saya
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                  <SidebarMenuItem>
                    <SidebarMenuButton isActive={onSearch} render={<NavLink to="/search" />}>
                      <SearchIcon />
                      Cari
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                  {user.agencyRole === "agency_admin" ? (
                    <SidebarMenuItem>
                      <SidebarMenuButton isActive={onUsers} render={<NavLink to="/users" />}>
                        <UserCogIcon />
                        Pengguna
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  ) : null}
                  {user.agencyRole === "agency_admin" ? (
                    <SidebarMenuItem>
                      <SidebarMenuButton isActive={onAudit} render={<NavLink to="/audit" />}>
                        <ScrollTextIcon />
                        Jejak audit
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  ) : null}
                </SidebarMenu>
              </nav>
            </SidebarGroupContent>
          </SidebarGroup>
          {/* Brand switcher: shows the open Brand and its Library menu. */}
          <section aria-labelledby="brand-scope" className="mx-2 mt-2 flex flex-col gap-1.5 border-t pt-3">
            <p id="brand-scope" className="px-1 text-xs text-muted-foreground">
              {brand ? "Brand" : "Brand terakhir dibuka"}
            </p>
            {brand ? (
              <div className="flex items-center gap-2.5 rounded-lg border bg-card p-1.5">
                <Monogram id={brand.id} name={brand.name} className="size-8 rounded-md text-xs" />
                <span className="flex min-w-0 flex-col">
                  <span className="truncate text-[0.8125rem] font-semibold">{brand.name}</span>
                  <span className="truncate text-xs text-muted-foreground">{brand.clientName}</span>
                </span>
              </div>
            ) : (
              <p className="px-1 text-meta text-muted-foreground">Brand yang dibuka tampil di sini.</p>
            )}
            {brand ? (
              <nav aria-labelledby="brand-library" className="flex flex-col gap-1 pt-2">
                <p id="brand-library" className="px-1 text-xs text-muted-foreground">
                  Library
                </p>
                <SidebarMenu>
                  <SidebarMenuItem>
                    <SidebarMenuButton isActive={onProducts || onSku} render={<NavLink to={`/brands/${brand.id}/products`} />}>
                      <BoxesIcon />
                      Product
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                  <SidebarMenuItem>
                    <SidebarMenuButton isActive={onScenes} render={<NavLink to={`/brands/${brand.id}/scenes`} />}>
                      <ImageIcon />
                      Scene
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                </SidebarMenu>
              </nav>
            ) : null}
          </section>
        </SidebarContent>
        <SidebarFooter className="gap-2">
          <ThemeToggle />
          <div className="flex items-center gap-2.5 rounded-[0.625rem] border p-2">
            <span
              aria-hidden="true"
              className="flex size-8 shrink-0 items-center justify-center rounded-full border border-border-strong bg-muted text-[0.72rem] font-bold"
            >
              {user.email.slice(0, 2).toUpperCase()}
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="truncate text-[0.8125rem] font-semibold">{user.email}</span>
              {user.roleLabel ? <span className="text-xs text-muted-foreground">{user.roleLabel}</span> : null}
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
          <Breadcrumbs crumbs={crumbs} />
        </header>
        <main
          id="main"
          tabIndex={-1}
          className="flex-1 overflow-auto border bg-background focus-visible:outline-none max-md:rounded-t-xl max-md:border-b-0 md:mr-2 md:mb-2 md:rounded-xl"
        >
          <div className="mx-auto flex w-full max-w-[85rem] flex-col gap-6 px-4 py-6 md:px-8 md:py-8">{children}</div>
        </main>
      </div>
      <Toaster />
    </SidebarProvider>
  );
}
