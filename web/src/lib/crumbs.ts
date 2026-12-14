export type Crumb = { to: string; label: string };

/**
 * What a route puts in `handle` to appear in the breadcrumb. `crumb` gets the route's loader data, which is undefined while
 * the loader has failed. `parents` names pages above this one that are not routes above it (the SKU page sits under its Brand's Products); they get the same loader data.
 */
export type CrumbHandle = { crumb: (data: unknown) => string | undefined; parents?: (params: Record<string, string | undefined>, data: unknown) => Crumb[] };

type Match = { pathname: string; params: Record<string, string | undefined>; handle: unknown; loaderData: unknown };

/** The breadcrumb trail: every matched route that names itself, outermost first. */
export function buildCrumbs(matches: Match[]): Crumb[] {
  return matches.flatMap((m) => {
    const handle = m.handle as CrumbHandle | undefined;
    const label = handle?.crumb(m.loaderData);
    return label ? [...(handle?.parents?.(m.params, m.loaderData) ?? []), { to: m.pathname, label }] : [];
  });
}
