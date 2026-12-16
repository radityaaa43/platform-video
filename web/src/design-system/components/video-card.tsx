import { ChevronRightIcon, ClapperboardIcon } from "lucide-react";
import { Link } from "react-router";

import { AspectRatio } from "@/design-system/ui/aspect-ratio";

/** A responsive grid of VideoCards, for the deliverables of one block such as a storyboard. */
export function VideoCardGrid({ children }: { children: React.ReactNode }) {
  return <ul className="grid grid-cols-[repeat(auto-fill,minmax(18rem,1fr))] gap-3">{children}</ul>;
}

/**
 * A card that links to one video deliverable: its poster (a muted clapperboard holds the place when it has none), a title,
 * a quiet line, the stage as a badge and a few labelled facts. Never put a link or a button inside it.
 */
export function VideoCard({
  to,
  poster,
  title,
  meta,
  badge,
  facts,
}: {
  to: string;
  poster?: string;
  title: string;
  meta?: React.ReactNode;
  badge?: React.ReactNode;
  /** Label and value pairs, one line each, such as QC and its result. */
  facts?: { label: string; value: string }[];
}) {
  return (
    <li className="flex overflow-hidden rounded-container border bg-card shadow-lift transition-colors hover:border-border-strong">
      <Link to={to} className="flex min-w-0 flex-1 items-stretch gap-3 p-3 focus-visible:outline-offset-[-2px] max-md:min-h-11">
        <AspectRatio ratio={9 / 16} className="w-16 shrink-0 self-start overflow-hidden rounded-lg bg-muted">
          {poster ? (
            <img src={poster} alt="" loading="lazy" className="absolute inset-0 size-full object-cover" />
          ) : (
            <ClapperboardIcon aria-hidden="true" className="absolute left-1/2 top-1/2 size-5 -translate-x-1/2 -translate-y-1/2 text-muted-foreground" />
          )}
        </AspectRatio>
        <span className="flex min-w-0 flex-1 flex-col gap-2">
          <span className="flex min-w-0 flex-col">
            <span className="text-section break-words">{title}</span>
            {meta ? <span className="text-meta text-muted-foreground">{meta}</span> : null}
          </span>
          {badge ? <span className="flex">{badge}</span> : null}
          {facts?.length ? (
            <dl className="mt-auto grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-meta">
              {facts.map((f) => (
                <div key={f.label} className="contents">
                  <dt className="text-muted-foreground">{f.label}</dt>
                  <dd>{f.value}</dd>
                </div>
              ))}
            </dl>
          ) : null}
        </span>
        <ChevronRightIcon className="size-4 shrink-0 self-center text-muted-foreground" aria-hidden="true" />
      </Link>
    </li>
  );
}
