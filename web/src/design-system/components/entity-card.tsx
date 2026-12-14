import { ChevronRightIcon } from "lucide-react";
import { Link } from "react-router";

/** A responsive grid of EntityCards, for objects with a picture such as Brands. */
export function EntityGrid({ children }: { children: React.ReactNode }) {
  return <ul className="grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-4">{children}</ul>;
}

/** A card that links to an object: a picture area (usually a Monogram), then its name and an optional quiet line. Never put a card inside it. */
export function EntityCard({ to, name, mark, meta }: { to: string; name: string; mark: React.ReactNode; meta?: React.ReactNode }) {
  return (
    <li className="flex flex-col overflow-hidden rounded-container border bg-card shadow-lift transition-colors hover:border-border-strong">
      <Link to={to} className="flex flex-1 flex-col focus-visible:outline-offset-[-2px]">
        <div className="flex h-28 items-center justify-center border-b bg-muted">{mark}</div>
        <span className="flex items-center justify-between gap-2 p-4">
          <span className="flex min-w-0 flex-col">
            <span className="text-section break-words">{name}</span>
            {meta ? <span className="text-meta text-muted-foreground">{meta}</span> : null}
          </span>
          <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        </span>
      </Link>
    </li>
  );
}
