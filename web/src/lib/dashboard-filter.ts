/** The Dashboard's Campaign filters as the URL keeps them, and as the API takes them. */
export type DashboardQuery = { clientId?: number; brandId?: number; ownerId?: number; deadline?: string; held?: "true" };

const id = (v: string | null) => (v && /^[1-9]\d*$/.test(v) ? Number(v) : undefined);

/** Reads the filters from the URL, leaving out whatever is not valid, so a mistyped link shows the unfiltered Dashboard instead of an error. */
export function dashboardQuery(params: URLSearchParams): DashboardQuery {
  const deadline = params.get("deadline");
  const query: DashboardQuery = { clientId: id(params.get("clientId")), brandId: id(params.get("brandId")), ownerId: id(params.get("ownerId")) };
  // The round trip rejects a date that does not exist, such as 2027-02-30, which Date.parse alone rolls over to March.
  const day = deadline && /^\d{4}-\d{2}-\d{2}$/.test(deadline) ? new Date(deadline) : null;
  if (day && !Number.isNaN(day.getTime()) && day.toISOString().slice(0, 10) === deadline) query.deadline = deadline!;
  if (params.get("held") === "true") query.held = "true";
  return Object.fromEntries(Object.entries(query).filter(([, v]) => v !== undefined));
}

/** The valid filters as a query string, "" for none: what the lists behind the totals take, so they cover the same rows. */
export function dashboardSearch(query: DashboardQuery): string {
  const s = new URLSearchParams(Object.entries(query).map(([k, v]) => [k, String(v)])).toString();
  return s ? `?${s}` : "";
}
