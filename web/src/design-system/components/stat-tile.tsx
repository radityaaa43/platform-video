/** One figure with its label. Shows "Data belum tersedia" instead of a made-up number when `value` is missing. */
export function StatTile({ label, value, hint }: { label: string; value?: React.ReactNode; hint?: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1 rounded-container bg-card p-4">
      <dt className="text-meta text-muted-foreground">{label}</dt>
      <dd className="text-2xl font-bold tracking-tight">{value ?? <span className="text-base font-semibold text-muted-foreground">Data belum tersedia</span>}</dd>
      {hint ? <dd className="text-meta text-muted-foreground">{hint}</dd> : null}
    </div>
  );
}

/** Lays StatTiles out in a responsive row. */
export function StatGrid({ children }: { children: React.ReactNode }) {
  return <dl className="grid grid-cols-[repeat(auto-fill,minmax(12rem,1fr))] gap-4">{children}</dl>;
}
