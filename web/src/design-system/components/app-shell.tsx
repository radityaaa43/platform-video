import { useEffect, useLayoutEffect, useRef } from "react";
import { ClipboardCheckIcon, LayoutDashboardIcon, LibraryBigIcon, LogOutIcon, PackageIcon, PaletteIcon, ScrollTextIcon, SearchIcon, Trash2Icon, UserCogIcon, UsersIcon } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { Form, Link, useLocation, useMatch, useNavigationType } from "react-router";

import { BrandNav } from "@/design-system/components/brand-nav";
import { Breadcrumbs } from "@/design-system/components/breadcrumbs";
import { Monogram } from "@/design-system/components/monogram";
import { NavigationProgress } from "@/design-system/components/navigation-progress";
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
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
  useSidebar,
} from "@/design-system/ui/sidebar";
import type { Crumb } from "@/lib/crumbs";

type Props = {
  /** `agencyRole` decides which navigation entries show: Client and Library Agency for Agency staff, Pengguna for the Agency Admin. `qcReviewer` (QC Reviewer on at least one Brand) shows Antrean QC. */
  user: { email: string; roleLabel?: string; agencyRole?: string | null; qcReviewer?: boolean };
  /**
   * The open Brand and its Client, when a Brand page is showing. `selfAssign` is set when the person holds no Brand Assignment on it
   * (an Agency Admin): the control to get one replaces the Brand menu, whose pages would all answer 404.
   */
  brand?: { id: number; name: string; clientName?: string; roleLabel?: string; selfAssign?: React.ReactNode };
  /** The Brand the person opened last that they may still open, shown outside a Brand. */
  lastBrand?: { id: number; name: string; clientName: string; roleLabel?: string };
  /** Takes waiting for this person's QC: the count on Antrean QC. Nothing shows at 0. */
  qcCount?: number;
  /** More Takes wait than the queue lists, so the count reads "100+". */
  qcMore?: boolean;
  /** Publication Packages waiting for this person's approval decision on the open Brand: the count on Persetujuan. Nothing shows at 0. */
  approvalCount?: number;
  crumbs: Crumb[];
  /** The notification bell, at the right of the top bar. */
  notifications?: React.ReactNode;
  children: React.ReactNode;
};

/** The phone navigation is a sheet over the page; going to a page closes it. */
function CloseNavOnNavigate() {
  const { pathname } = useLocation();
  const { setOpenMobile } = useSidebar();
  useEffect(() => setOpenMobile(false), [pathname, setOpenMobile]);
  return null;
}

/** The scrolling part of the sidebar. Going to a page, or opening the phone sheet, brings the current item into view. */
function SidebarScroll({ children }: { children: React.ReactNode }) {
  const { pathname } = useLocation();
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const box = ref.current;
    const item = box?.querySelector("[aria-current]");
    if (!box || !item) return;
    // Not scrollIntoView: Chrome then starts the next Tab at the item, past the skip link.
    const gap = 24; // the box's scroll-py-6
    const { top, bottom } = box.getBoundingClientRect();
    const at = item.getBoundingClientRect();
    if (at.top < top + gap) box.scrollTop -= top + gap - at.top;
    else if (at.bottom > bottom - gap) box.scrollTop += at.bottom - bottom + gap;
  }, [pathname]);
  return (
    <SidebarContent ref={ref} className="scroll-cue scroll-py-6">
      {children}
    </SidebarContent>
  );
}

/**
 * The working panel scrolls, not the window, so the router's ScrollRestoration cannot serve it. A new page starts at the top, Back and
 * Forward return to where the person was, and a change within the page (a filter, a tab, a #link) leaves the position alone.
 * shortcut: positions live in memory, so a reload forgets them; keep them in sessionStorage if that is missed.
 */
function useScrollPosition() {
  const { key, pathname, hash } = useLocation();
  const type = useNavigationType();
  const ref = useRef<HTMLElement>(null);
  const positions = useRef(new Map<string, number>());
  const shownPath = useRef(pathname);
  const entry = `${key} ${pathname}${hash}`; // the skip link's entry has the key of the first page, "default"
  useLayoutEffect(() => {
    const top = (type === "POP" ? positions.current.get(entry) : undefined) ?? (pathname === shownPath.current ? undefined : 0);
    shownPath.current = pathname;
    if (top !== undefined) ref.current!.scrollTop = top;
  }, [entry, pathname, type]);
  // Again once the page's own effects ran: one that scrolls to its #link must not win over the place the person left.
  useEffect(() => {
    const saved = type === "POP" ? positions.current.get(entry) : undefined;
    if (saved !== undefined) ref.current!.scrollTop = saved;
    positions.current.set(entry, ref.current!.scrollTop);
  }, [entry, type]);
  return { ref, onScroll: (e: React.UIEvent<HTMLElement>) => void positions.current.set(entry, e.currentTarget.scrollTop) };
}

function BrandCard({ brand }: { brand: { id: number; name: string; clientName?: string; roleLabel?: string } }) {
  return (
    <div className="flex items-center gap-2.5 rounded-lg border bg-card p-1.5">
      <Monogram id={brand.id} name={brand.name} className="size-8 rounded-md text-xs" />
      <span className="flex min-w-0 flex-col">
        <span className="truncate text-[0.8125rem] font-semibold">{brand.name}</span>
        <span className="truncate text-xs text-muted-foreground">{brand.clientName}</span>
        {brand.roleLabel ? <span className="truncate text-xs text-muted-foreground">{brand.roleLabel}</span> : null}
      </span>
    </div>
  );
}

/**
 * One sidebar link. `aria-current` is set from `active` alone: NavLink would also mark every parent path ("/brands" on a Brand page),
 * and the sidebar must show exactly one current item.
 */
function NavItem({ to, active, icon: Icon, badge, children }: { to: string; active: boolean; icon: LucideIcon; badge?: React.ReactNode; children: React.ReactNode }) {
  return (
    <SidebarMenuItem>
      <SidebarMenuButton isActive={active} render={<Link to={to} aria-current={active ? "page" : undefined} />}>
        <Icon />
        {children}
      </SidebarMenuButton>
      {badge ? <SidebarMenuBadge>{badge}</SidebarMenuBadge> : null}
    </SidebarMenuItem>
  );
}

/** The signed-in frame: skip link, sidebar (navigation, Brand scope, theme, user), top bar with breadcrumb, and the working panel. */
export function AppShell({ user, brand, lastBrand, qcCount = 0, qcMore = false, approvalCount = 0, crumbs, notifications, children }: Props) {
  const onDashboard = useMatch("/dashboard") !== null;
  const onClients = useMatch("/clients/*") !== null;
  const onBrands = useMatch("/brands") !== null; // inside a Brand its own menu holds the current page
  const onAgency = useMatch("/agency/*") !== null;
  const onSearch = useMatch("/search") !== null;
  const onQC = useMatch("/qc") !== null;
  const onUsers = useMatch("/users") !== null;
  const onAudit = useMatch("/audit") !== null;
  const onPurgeReady = useMatch("/purge-ready") !== null;
  const onDesignSystem = useMatch("/design-system") !== null;
  const panel = useScrollPosition();
  return (
    <SidebarProvider className="h-svh overflow-hidden">
      <a
        href="#main"
        className="fixed top-3 left-3 z-[100] -translate-y-20 rounded-lg bg-primary px-3.5 py-2 text-sm font-semibold text-primary-foreground focus:translate-y-0"
      >
        Langsung ke konten
      </a>
      <CloseNavOnNavigate />
      <NavigationProgress />
      <Sidebar variant="inset">
        <SidebarHeader>
          <Link to="/dashboard" className="rounded-md px-1.5 py-1" aria-label="Studio, ke Dashboard">
            <StudioMark />
          </Link>
        </SidebarHeader>
        <SidebarScroll>
          <SidebarGroup>
            <SidebarGroupContent>
              <nav aria-label="Navigasi utama">
                <SidebarMenu>
                  <NavItem to="/dashboard" active={onDashboard} icon={LayoutDashboardIcon}>
                    Dashboard
                  </NavItem>
                  {user.agencyRole ? (
                    <NavItem to="/clients" active={onClients} icon={UsersIcon}>
                      Client
                    </NavItem>
                  ) : null}
                  <NavItem to="/brands" active={onBrands} icon={PackageIcon}>
                    Brand saya
                  </NavItem>
                  {user.agencyRole ? (
                    <NavItem to="/agency" active={onAgency} icon={LibraryBigIcon}>
                      Library Agency
                    </NavItem>
                  ) : null}
                  <NavItem to="/search" active={onSearch} icon={SearchIcon}>
                    Cari
                  </NavItem>
                  {user.qcReviewer ? (
                    <NavItem
                      to="/qc"
                      active={onQC}
                      icon={ClipboardCheckIcon}
                      badge={
                        qcCount > 0 ? (
                          <>
                            {qcCount}
                            {qcMore ? "+" : null}
                            <span className="sr-only"> Take menunggu QC</span>
                          </>
                        ) : undefined
                      }
                    >
                      Antrean QC
                    </NavItem>
                  ) : null}
                  {user.agencyRole === "agency_admin" ? (
                    <NavItem to="/users" active={onUsers} icon={UserCogIcon}>
                      Pengguna
                    </NavItem>
                  ) : null}
                  {user.agencyRole === "agency_admin" ? (
                    <NavItem to="/audit" active={onAudit} icon={ScrollTextIcon}>
                      Jejak audit
                    </NavItem>
                  ) : null}
                  {user.agencyRole === "agency_admin" ? (
                    <NavItem to="/purge-ready" active={onPurgeReady} icon={Trash2Icon}>
                      Siap dihapus permanen
                    </NavItem>
                  ) : null}
                </SidebarMenu>
              </nav>
            </SidebarGroupContent>
          </SidebarGroup>
          {/* Brand switcher: the open Brand and its menu (BrandNav), or the Brand opened last. Nothing when there is neither. */}
          {brand || lastBrand ? (
            <section aria-labelledby="brand-scope" className="mx-2 mt-2 flex flex-col gap-1.5 border-t pt-3">
              <p id="brand-scope" className="px-1 text-xs text-muted-foreground">
                {brand ? "Brand" : "Brand terakhir dibuka"}
              </p>
              {brand ? (
                <>
                  <BrandCard brand={brand} />
                  {brand.selfAssign ? (
                    <div className="flex flex-col items-start gap-2 px-1 pt-1">
                      <p className="text-meta text-muted-foreground">Anda belum ditetapkan ke Brand ini.</p>
                      {brand.selfAssign}
                    </div>
                  ) : (
                    <BrandNav brandId={brand.id} approvalCount={approvalCount} />
                  )}
                </>
              ) : lastBrand ? (
                <Link
                  to={`/brands/${lastBrand.id}`}
                  className="rounded-lg outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <BrandCard brand={lastBrand} />
                </Link>
              ) : null}
            </section>
          ) : null}
        </SidebarScroll>
        <SidebarFooter className="gap-2">
          {user.agencyRole ? (
            <nav aria-label="Alat staf">
              <SidebarMenu>
                <NavItem to="/design-system" active={onDesignSystem} icon={PaletteIcon}>
                  Design system
                </NavItem>
              </SidebarMenu>
            </nav>
          ) : null}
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
          {notifications ? <div className="ml-auto">{notifications}</div> : null}
        </header>
        {/* A focused field stops above the sticky save bar (ReviewActions) instead of under it. */}
        <main
          {...panel}
          id="main"
          tabIndex={-1}
          className="flex-1 overflow-auto border bg-background has-data-[slot=review-actions]:scroll-pb-36 focus-visible:outline-none max-md:rounded-t-xl max-md:border-b-0 md:mr-2 md:mb-2 md:rounded-xl"
        >
          <div className="mx-auto flex w-full max-w-[85rem] flex-col gap-6 px-4 py-6 md:px-8 md:py-8">{children}</div>
        </main>
      </div>
      <Toaster />
    </SidebarProvider>
  );
}
