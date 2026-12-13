import { cn } from "@/lib/utils";

const tiles = 6; // --identity-1 .. --identity-6 in index.css

/** Initials of the first two words: the stand-in for a logo until logos can be uploaded. The id picks the tile, so a name keeps its color when renamed. */
export function Monogram({ id, name, className }: { id: number; name: string; className?: string }) {
  const initials = name
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => [...word][0])
    .join("")
    .toUpperCase();
  return (
    <span
      aria-hidden="true"
      style={{ backgroundColor: `var(--identity-${(id % tiles) + 1})` }}
      className={cn("flex size-10 shrink-0 items-center justify-center rounded-[0.625rem] text-sm font-bold text-white", className)}
    >
      {initials}
    </span>
  );
}
