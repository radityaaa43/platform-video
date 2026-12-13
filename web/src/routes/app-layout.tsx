import { UsersIcon } from "lucide-react";
import { Form, NavLink, Outlet, redirect, useLoaderData } from "react-router";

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
  const { data } = await api.GET("/session");
  if (!data) throw redirect("/login");
  setCsrfToken(data.csrfToken);
  return data;
}

export async function signOutAction() {
  await api.DELETE("/session");
  setCsrfToken("");
  return redirect("/login");
}

export function AppLayout() {
  const { user } = useLoaderData<typeof appLoader>();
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
                  <SidebarMenuItem>
                    <NavLink to="/clients">
                      {({ isActive }) => (
                        <SidebarMenuButton isActive={isActive} render={<span />}>
                          <UsersIcon />
                          Client
                        </SidebarMenuButton>
                      )}
                    </NavLink>
                  </SidebarMenuItem>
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
            <Button type="submit" variant="outline" className="w-full">
              Keluar
            </Button>
          </Form>
        </SidebarFooter>
      </Sidebar>
      <SidebarInset>
        <header className="flex h-14 items-center gap-2 border-b px-4">
          <SidebarTrigger aria-label="Buka atau tutup navigasi" />
        </header>
        <div className="flex flex-col gap-6 p-4 md:p-6">
          <Outlet />
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}
