import { cn } from "cn";

/** Labelled facts of one object, such as a Campaign's brief: the label above its value, two columns from the tablet width,
 * or one when `stacked` in a narrow place such as a tile. Line breaks in a value are kept. */
export function DetailList({ items, stacked }: { items: { label: string; value: React.ReactNode }[]; stacked?: boolean }) {
  return (
    <dl className={cn("grid gap-x-8 gap-y-4", !stacked && "md:grid-cols-2")}>
      {items.map((item) => (
        <div key={item.label} className="flex min-w-0 flex-col gap-1">
          <dt className="text-meta text-muted-foreground">{item.label}</dt>
          <dd className="whitespace-pre-line break-words">{item.value}</dd>
        </div>
      ))}
    </dl>
  );
}
