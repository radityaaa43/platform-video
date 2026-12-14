import { StatusBadge } from "@/design-system/components/status-badge";
import { cn } from "@/lib/utils";

type Segment = { id: string | number; label: string; seconds: number };

/**
 * The parts of a video laid end to end on a time bar, with the total set against a target. Reads "Sesuai target" when the
 * total equals it, and says by how many seconds it falls short or runs over otherwise. The bar is drawn to the larger of
 * the total and the target, with a mark at the target.
 */
export function DurationTimeline({ segments, targetSeconds, className }: { segments: Segment[]; targetSeconds: number; className?: string }) {
  const total = segments.reduce((sum, s) => sum + s.seconds, 0);
  const scale = Math.max(total, targetSeconds, 1);
  const gap = total - targetSeconds;
  return (
    <div className={cn("flex flex-col gap-3", className)}>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <p className="text-meta text-muted-foreground">
          Total <strong className="text-base font-bold text-foreground">{total}</strong> dari target <strong className="text-base font-bold text-foreground">{targetSeconds}</strong> detik
        </p>
        {gap === 0 ? <StatusBadge tone="pass">Sesuai target</StatusBadge> : <StatusBadge tone={gap < 0 ? "waiting" : "fail"}>{gap < 0 ? `Kurang ${-gap} detik` : `Lebih ${gap} detik`}</StatusBadge>}
      </div>
      <div role="img" aria-label={`Linimasa ${segments.length} Shot, total ${total} dari target ${targetSeconds} detik`} className="relative flex h-9 gap-0.5 rounded-lg bg-muted p-1">
        {segments.map((s) => (
          <div
            key={s.id}
            style={{ width: `${(s.seconds / scale) * 100}%` }}
            title={`${s.label}, ${s.seconds} detik`}
            className="flex min-w-0 items-center justify-center overflow-hidden rounded-md bg-primary text-xs font-semibold text-primary-foreground"
          >
            <span aria-hidden="true" className="truncate px-1">
              {s.seconds}
            </span>
          </div>
        ))}
        <span aria-hidden="true" style={{ left: `${(targetSeconds / scale) * 100}%` }} className="absolute inset-y-0 w-0.5 -translate-x-1/2 rounded-full bg-foreground" />
      </div>
    </div>
  );
}
