import { AudioLinesIcon, BoxesIcon, ClapperboardIcon, FileCheck2Icon, HouseIcon, ImageIcon, SendIcon, ShieldCheckIcon, SlidersHorizontalIcon, UserRoundIcon, type LucideIcon } from "lucide-react";
import { NavLink, matchPath, useLocation } from "react-router";

import { SidebarMenu, SidebarMenuButton, SidebarMenuItem } from "@/design-system/ui/sidebar";

type Entry = { label: string; to: string; icon: LucideIcon; also?: string[] };

/**
 * The open Brand's navigation, in the AppShell sidebar under the Brand card: one list of groups. Add an entry or a
 * group here and nowhere else. `to` is the page under `/brands/:brandId/` ("" is the Brand overview itself); `also` names other pages that keep it active.
 */
const groups: { label: string; entries: Entry[] }[] = [
  {
    label: "Produksi",
    entries: [
      { label: "Ringkasan", to: "", icon: HouseIcon },
      { label: "Campaign", to: "campaigns", icon: ClapperboardIcon, also: ["campaigns/*"] },
      { label: "Publikasi", to: "publication", icon: SendIcon },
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
      { label: "Approved Claim", to: "claims", icon: FileCheck2Icon },
      { label: "Usage Grant", to: "usage-grants", icon: ShieldCheckIcon },
    ],
  },
  {
    label: "Kelola",
    entries: [{ label: "Pengaturan Brand", to: "settings", icon: SlidersHorizontalIcon }],
  },
];

export function BrandNav({ brandId }: { brandId: number }) {
  const { pathname } = useLocation();
  const active = (e: Entry) => [e.to, ...(e.also ?? [])].some((p) => matchPath(`/brands/${brandId}${p && `/${p}`}`, pathname));
  return (
    <>
      {groups.map((g) => {
        const id = `brand-nav-${g.label.replace(/\W+/g, "-").toLowerCase()}`;
        return (
          <nav key={g.label} aria-labelledby={id} className="flex flex-col gap-1 pt-2">
            <p id={id} className="px-1 text-xs text-muted-foreground">
              {g.label}
            </p>
            <SidebarMenu>
              {g.entries.map((e) => (
                <SidebarMenuItem key={e.to}>
                  <SidebarMenuButton isActive={active(e)} render={<NavLink to={`/brands/${brandId}${e.to && `/${e.to}`}`} />}>
                    <e.icon />
                    {e.label}
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </nav>
        );
      })}
    </>
  );
}
