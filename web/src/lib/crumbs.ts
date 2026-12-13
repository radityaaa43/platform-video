export type Crumb = { to: string; label: string };

/** What a route puts in `handle` to appear in the breadcrumb. It gets the route's loader data, which is undefined while the loader has failed. */
export type CrumbHandle = { crumb: (data: unknown) => string | undefined };

type Match = { pathname: string; handle: unknown; loaderData: unknown };

/** The breadcrumb trail: every matched route that names itself, outermost first. */
export function buildCrumbs(matches: Match[]): Crumb[] {
  return matches.flatMap((m) => {
    const label = (m.handle as CrumbHandle | undefined)?.crumb(m.loaderData);
    return label ? [{ to: m.pathname, label }] : [];
  });
}
