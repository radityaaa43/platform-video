import { Fragment } from "react";
import { Link } from "react-router";

import { Breadcrumb, BreadcrumbItem, BreadcrumbLink, BreadcrumbList, BreadcrumbPage, BreadcrumbSeparator } from "@/design-system/ui/breadcrumb";
import type { Crumb } from "@/lib/crumbs";
import { cn } from "@/lib/utils";

/** The trail to the current page. On a phone only the current page shows; its parent link is the page's back link. */
export function Breadcrumbs({ crumbs, className }: { crumbs: Crumb[]; className?: string }) {
  return (
    <Breadcrumb aria-label="Breadcrumb" className={cn("min-w-0", className)}>
      <BreadcrumbList className="flex-nowrap">
        {crumbs.map((c, i) => {
          const last = i === crumbs.length - 1;
          return (
            <Fragment key={c.to}>
              {i > 0 ? <BreadcrumbSeparator className="max-md:hidden" /> : null}
              <BreadcrumbItem className={cn("min-w-0", !last && "max-md:hidden")}>
                {last ? <BreadcrumbPage className="truncate">{c.label}</BreadcrumbPage> : <BreadcrumbLink render={<Link to={c.to} />}>{c.label}</BreadcrumbLink>}
              </BreadcrumbItem>
            </Fragment>
          );
        })}
      </BreadcrumbList>
    </Breadcrumb>
  );
}
