import { cn } from "@/lib/utils";

// Dark enough for white text at 4.5:1 or better; the id picks one, so a name keeps its color when renamed.
const colors = ["#4144aa", "#1f6b57", "#8a3b5c", "#8a5a12", "#2d5f8a", "#6b4aa0"];

/** Initials of the first two words: the stand-in for a logo until logos can be uploaded. */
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
      style={{ backgroundColor: colors[id % colors.length] }}
      className={cn("flex size-10 shrink-0 items-center justify-center rounded-lg text-sm font-semibold text-white", className)}
    >
      {initials}
    </span>
  );
}
