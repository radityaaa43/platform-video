import { PackageIcon, ScrollTextIcon, UserCogIcon, UsersIcon } from "lucide-react";
import { Form, NavLink, Outlet, redirect, useLoaderData, useMatch } from "react-router";

import { api, setCsrfToken } from "@/api/client";
import { Button } from "@/components/ui/button";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
} from "@/components/ui/sidebar";
import { roleLabel } from "@/messages";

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

export function AppLayout() {
  const { user } = useLoaderData<typeof appLoader>();
  const onClients = useMatch("/clients/*") !== null;
  const onBrands = useMatch("/brands/*") !== null;
  const onUsers = useMatch("/users") !== null;
  const onAudit = useMatch("/audit") !== null;
  return (
    <SidebarProvider>
      <Sidebar>
        <SidebarHeader>
          <span className="px-2 py-1 text-base font-semibold">Studio</span>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupContent>
              <nav aria-label="Navigasi utama">
                <SidebarMenu>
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
        </SidebarContent>
        <SidebarFooter>
          <div className="flex flex-col gap-1 px-2 text-sm">
            <span className="truncate font-medium">{user.email}</span>
            {user.agencyRole ? <span className="text-muted-foreground">{roleLabel[user.agencyRole]}</span> : null}
          </div>
          <Form method="post" action="/logout">
            <Button type="submit" variant="outline" className="w-full max-md:h-11">
              Keluar
            </Button>
          </Form>
        </SidebarFooter>
      </Sidebar>
      <SidebarInset>
        <header className="flex h-14 items-center gap-2 border-b px-4">
          <SidebarTrigger className="max-md:size-11" />
        </header>
        <div className="flex flex-col gap-6 p-4 md:p-6">
          <Outlet />
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}
