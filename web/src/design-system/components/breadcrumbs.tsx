import { Link } from "react-router";

import type { Crumb } from "@/lib/crumbs";
import { cn } from "@/lib/utils";

/** The trail to the current page. On a phone only the current page shows; its parent link is the page's back link. */
export function Breadcrumbs({ crumbs, className }: { crumbs: Crumb[]; className?: string }) {
  return (
    <nav aria-label="Breadcrumb" className={cn("min-w-0", className)}>
      <ol className="flex items-center gap-1.5 text-[0.84rem]">
        {crumbs.map((c, i) => {
          const last = i === crumbs.length - 1;
          return (
            <li key={c.to} className={cn("flex min-w-0 items-center gap-1.5", !last && "max-md:hidden")}>
              {i > 0 ? (
                <span aria-hidden="true" className="text-muted-foreground max-md:hidden">
                  /
                </span>
              ) : null}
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
