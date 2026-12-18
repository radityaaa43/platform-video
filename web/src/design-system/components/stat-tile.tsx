import { Link } from "react-router";

/**
 * One figure with its label. Shows "Data belum tersedia" (or `unavailable`) instead of a made-up number when `value` is missing.
 * `to` adds a "Lihat daftar" ("See the list") link under the figure, for a count that opens the records it counts.
 */
export function StatTile({ label, value, hint, unavailable = "Data belum tersedia", to }: { label: string; value?: React.ReactNode; hint?: React.ReactNode; unavailable?: string; to?: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-1 rounded-container bg-card p-3 sm:p-4">
      <dt className="text-meta text-muted-foreground">{label}</dt>
      <dd className="text-xl font-bold tracking-tight sm:text-2xl">{value ?? <span className="text-base font-semibold text-muted-foreground">{unavailable}</span>}</dd>
      {hint ? <dd className="text-meta text-muted-foreground">{hint}</dd> : null}
      {to ? (
        <dd>
          <Link to={to} className="inline-flex items-center text-meta font-semibold text-primary underline-offset-4 hover:underline max-md:min-h-11">
            Lihat daftar<span className="sr-only">: {label}</span>
          </Link>
        </dd>
      ) : null}
    </div>
  );
}

/** Lays StatTiles out in a responsive row: two columns on a phone, so a handful of figures stays short. */
export function StatGrid({ children }: { children: React.ReactNode }) {
  return <dl className="grid grid-cols-2 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(12rem,1fr))] sm:gap-4">{children}</dl>;
}
