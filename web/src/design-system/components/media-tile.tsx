import { useState } from "react";
import { ClapperboardIcon, PlayIcon } from "lucide-react";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { cn } from "@/lib/utils";

/**
 * One video as a 9:16 tile: its poster with a play button, then its name, a quiet line, status badges and actions. A still
 * (a portrait) uses `ratio` and `playable={false}`.
 * `player` (a VideoPlayer) takes the place of the poster while the video plays in place. `selected` outlines the tile.
 * Put tiles in a `MediaGrid`: one per row on a phone, several from the tablet width.
 */
export function MediaTile({
  label,
  poster,
  player,
  onPlay,
  playable = true,
  selected,
  ratio = 9 / 16,
  meta,
  badges,
  actions,
}: {
  label: string;
  poster?: string;
  player?: React.ReactNode;
  onPlay: () => void;
  /** False when the file is gone (Purged): the tile shows no play button. */
  playable?: boolean;
  selected?: boolean;
  /** Width over height of the poster area: 9:16 for video, 3:4 for a portrait. */
  ratio?: number;
  meta?: React.ReactNode;
  badges?: React.ReactNode;
  actions?: React.ReactNode;
}) {
  const [broken, setBroken] = useState(false); // a poster that fails to load falls back to the placeholder
  return (
    <li className={cn("flex max-w-64 flex-col gap-3 rounded-container border bg-card p-3 sm:max-w-none", selected && "border-primary ring-2 ring-primary")}>
      {player ?? (
        <AspectRatio ratio={ratio} className="overflow-hidden rounded-container bg-muted">
          {poster && !broken ? (
            <img src={poster} alt="" loading="lazy" onError={() => setBroken(true)} className="absolute inset-0 size-full object-cover" />
          ) : (
            <ClapperboardIcon aria-hidden="true" className="absolute left-1/2 top-1/2 size-8 -translate-x-1/2 -translate-y-1/2 text-muted-foreground" />
          )}
          {playable ? (
            <button
              type="button"
              onClick={onPlay}
              aria-label={`Putar ${label}`}
              className="group absolute inset-0 flex items-center justify-center focus-visible:outline-offset-[-2px]"
            >
              <span className="flex size-12 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-lift transition-colors group-hover:opacity-90">
                <PlayIcon aria-hidden="true" className="size-5" />
              </span>
            </button>
          ) : null}
        </AspectRatio>
      )}
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-section">{label}</span>
        {meta ? <span className="text-meta text-muted-foreground">{meta}</span> : null}
      </div>
      {badges ? <div className="flex flex-wrap gap-1.5">{badges}</div> : null}
      {actions ? <div className="mt-auto flex flex-wrap gap-2">{actions}</div> : null}
    </li>
  );
}

/** The grid of MediaTiles: one column on a phone, as many as fit from 640 px. */
export function MediaGrid({ children }: { children: React.ReactNode }) {
  return <ul className="grid grid-cols-1 gap-4 sm:grid-cols-[repeat(auto-fill,minmax(11rem,1fr))]">{children}</ul>;
}
