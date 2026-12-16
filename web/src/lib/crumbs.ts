export type Crumb = { to: string; label: string };

/**
 * What a route puts in `handle` to appear in the breadcrumb. `crumb` gets the route's loader data, which is undefined while
 * the loader has failed. `parents` names pages above this one that are not routes above it (the SKU page sits under its Brand's Products); they get the same loader data.
 */
export type CrumbHandle = { crumb: (data: unknown) => string | undefined; parents?: (params: Record<string, string | undefined>, data: unknown) => Crumb[] };

type Match = { pathname: string; params: Record<string, string | undefined>; handle: unknown; loaderData: unknown };

/** The document title, "Page, Brand, Studio": the page is the last crumb, the scope the Brand or else the crumb above it. */
export function buildTitle(crumbs: Crumb[], brandName?: string): string {
  const page = crumbs.at(-1)?.label;
  const scope = brandName && brandName !== page ? brandName : crumbs.at(-2)?.label;
  return [page, scope, "Studio"].filter(Boolean).join(", ");
}

/** The breadcrumb trail: every matched route that names itself, outermost first. */
export function buildCrumbs(matches: Match[]): Crumb[] {
  return matches.flatMap((m) => {
    const handle = m.handle as CrumbHandle | undefined;
    const label = handle?.crumb(m.loaderData);
    return label ? [...(handle?.parents?.(m.params, m.loaderData) ?? []), { to: m.pathname, label }] : [];
  });
}
