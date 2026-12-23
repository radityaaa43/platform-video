import { AudioLinesIcon, BoxesIcon, ChartColumnIcon, ClapperboardIcon, ClipboardCheckIcon, FileCheck2Icon, HouseIcon, ImageIcon, SendIcon, ShieldCheckIcon, SlidersHorizontalIcon, UserRoundIcon, type LucideIcon } from "lucide-react";
import { Link, matchPath, useLocation } from "react-router";

import { useIsClientViewer } from "@/lib/brand-roles";
import { SidebarMenu, SidebarMenuBadge, SidebarMenuButton, SidebarMenuItem } from "@/design-system/ui/sidebar";

type Entry = { label: string; to: string; icon: LucideIcon; also?: string[]; notForClientViewer?: boolean };

/**
 * The open Brand's navigation, in the AppShell sidebar under the Brand card: one list of groups. Add an entry or a
 * group here and nowhere else. `to` is the page under `/brands/:brandId/` ("" is the Brand overview itself); `also` names other pages that keep it active; `notForClientViewer` drops the entry for someone who is only a Client Viewer, whose request for that page is refused.
 */
const groups: { label: string; entries: Entry[] }[] = [
  {
    label: "Produksi",
    entries: [
      { label: "Ringkasan", to: "", icon: HouseIcon },
      { label: "Campaign", to: "campaigns", icon: ClapperboardIcon, also: ["campaigns/*"] },
      { label: "Persetujuan", to: "approvals", icon: ClipboardCheckIcon, also: ["approvals/*"], notForClientViewer: true },
      { label: "Publikasi", to: "publication", icon: SendIcon, also: ["posts/*"], notForClientViewer: true },
      { label: "Performance Report", to: "performance-report", icon: ChartColumnIcon },
    ],
  },
  {
    label: "Library",
    entries: [
      { label: "Product", to: "products", icon: BoxesIcon, also: ["skus/*"] },
      { label: "Scene", to: "scenes", icon: ImageIcon },
      { label: "Character", to: "characters", icon: UserRoundIcon, also: ["characters/*"] },
      { label: "Voice", to: "voices", icon: AudioLinesIcon },
    ],
  },
  {
    label: "Klaim & izin",
    entries: [
      { label: "Klaim yang disetujui", to: "claims", icon: FileCheck2Icon, notForClientViewer: true },
      { label: "Izin pakai", to: "usage-grants", icon: ShieldCheckIcon, notForClientViewer: true },
    ],
  },
  {
    label: "Kelola",
    entries: [{ label: "Pengaturan Brand", to: "settings", icon: SlidersHorizontalIcon, notForClientViewer: true }],
  },
];

/** `approvalCount`: packages waiting for this person's decision, shown on Persetujuan (nothing at 0). */
export function BrandNav({ brandId, approvalCount = 0 }: { brandId: number; approvalCount?: number }) {
  const { pathname } = useLocation();
  const clientViewerOnly = useIsClientViewer(brandId);
  const active = (e: Entry) => [e.to, ...(e.also ?? [])].some((p) => matchPath(`/brands/${brandId}${p && `/${p}`}`, pathname));
  return (
    <>
      {groups.map((g) => {
        const entries = g.entries.filter((e) => !(clientViewerOnly && e.notForClientViewer));
        if (entries.length === 0) return null;
        const id = `brand-nav-${g.label.replace(/\W+/g, "-").toLowerCase()}`;
        return (
          <nav key={g.label} aria-labelledby={id} className="flex flex-col gap-1 pt-2">
            <p id={id} className="px-1 text-xs text-muted-foreground">
              {g.label}
            </p>
            <SidebarMenu>
              {entries.map((e) => (
                <SidebarMenuItem key={e.to}>
                  {/* aria-current is set here, not by NavLink, whose prefix match would also mark Ringkasan on every page of the Brand. */}
                  <SidebarMenuButton isActive={active(e)} render={<Link to={`/brands/${brandId}${e.to && `/${e.to}`}`} aria-current={active(e) ? "page" : undefined} />}>
                    <e.icon />
                    {e.label}
                  </SidebarMenuButton>
                  {e.to === "approvals" && approvalCount > 0 ? (
                    <SidebarMenuBadge>
                      {approvalCount}
                      <span className="sr-only"> paket posting menunggu keputusan Anda</span>
                    </SidebarMenuBadge>
                  ) : null}
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </nav>
        );
      })}
    </>
  );
}
