import { MoonIcon, SunIcon } from "lucide-react";

import { Button } from "@/design-system/ui/button";
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem } from "@/design-system/ui/sidebar";
import { toggleTheme, useTheme } from "@/lib/theme";

/** Switches between the light and dark theme and saves the choice. The label names the theme it switches to. */
export function ThemeToggle({ variant = "sidebar" }: { variant?: "sidebar" | "button" }) {
  const dark = useTheme() === "dark";
  const Icon = dark ? SunIcon : MoonIcon;
  const label = dark ? "Mode terang" : "Mode gelap";
  if (variant === "button") {
    return (
      <Button variant="outline" onClick={toggleTheme} className="max-md:h-11">
        <Icon aria-hidden="true" />
        {label}
      </Button>
    );
  }
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton onClick={toggleTheme}>
          <Icon />
          {label}
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
