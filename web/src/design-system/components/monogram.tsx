import { cn } from "@/lib/utils";

const tiles = 6; // --identity-1 .. --identity-6 in tokens.css

/** Initials of the first two words, or "?" for a blank name. */
export function initialsOf(name: string): string {
  const initials = name
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => [...word][0] ?? "")
    .join("")
    .toUpperCase();
  return initials || "?";
}

/**
 * Tiles for a list: each id keeps its own tile (id % 6), except that a later name with the same initials as an earlier
 * one moves to the next tile that earlier name does not use. Pass the result to `Monogram`'s `tile`.
 */
export function monogramTiles(items: { id: number; name: string }[]): Map<number, number> {
  const taken = new Map<string, Set<number>>(); // initials -> tiles in use
  const out = new Map<number, number>();
  for (const { id, name } of items) {
    const initials = initialsOf(name);
    const used = taken.get(initials) ?? new Set<number>();
    let tile = id % tiles;
    for (let step = 0; step < tiles && used.has(tile); step++) tile = (tile + 1) % tiles;
    if (used.size < tiles) used.add(tile); // with all six taken, the id's own tile stays
    taken.set(initials, used);
    out.set(id, tile);
  }
  return out;
}

/** The stand-in for a logo until logos can be uploaded. The id picks the tile, so a name keeps its color when renamed; `tile` overrides it (see `monogramTiles`). */
export function Monogram({ id, name, tile, className }: { id: number; name: string; tile?: number; className?: string }) {
  return (
    <span
      aria-hidden="true"
      style={{ backgroundColor: `var(--identity-${(tile ?? id % tiles) + 1})` }}
      className={cn("flex size-10 shrink-0 items-center justify-center rounded-[0.625rem] text-sm font-bold text-identity-foreground", className)}
    >
      {initialsOf(name)}
    </span>
  );
}
