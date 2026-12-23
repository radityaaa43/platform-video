import { ChevronRightIcon } from "lucide-react";
import { Link } from "react-router";

import { cn } from "@/lib/utils";

/** Rows sitting directly on the page between dividers, with no box around them. */
export function DataList({ children, className }: { children: React.ReactNode; className?: string }) {
  return <ul className={cn("flex flex-col divide-y border-y", className)}>{children}</ul>;
}

type RowProps = {
  title: React.ReactNode;
  /** A second line under the title. */
  meta?: React.ReactNode;
  leading?: React.ReactNode;
  /** Badges, counts or a row action, aligned to the end. */
  trailing?: React.ReactNode;
  /** Makes the whole row one link with a chevron. Leave it out when the row holds its own controls. */
  to?: string;
  /** The row's anchor, for a link that opens the page at this row. */
  id?: string;
};

export function DataListRow({ title, meta, leading, trailing, to, id }: RowProps) {
  const body = (
    <>
      {leading}
      <span className={cn("flex min-w-0 flex-1 flex-col", !to && "max-md:basis-full")}>
        <span className={cn("font-semibold", to ? "truncate" : "break-words")}>{title}</span>
        {meta ? <span className="text-meta text-muted-foreground">{meta}</span> : null}
      </span>
      {trailing ? <span className={cn("flex items-center gap-2 text-meta text-muted-foreground", to ? "shrink-0" : "flex-wrap")}>{trailing}</span> : null}
    </>
  );
  if (to) {
    return (
      <li id={id} className="scroll-mt-20">
        <Link to={to} className="-mx-3 flex min-h-16 items-center gap-3.5 rounded-lg px-3 py-3 transition-colors hover:bg-muted">
          {body}
          <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        </Link>
      </li>
    );
  }
  return <li id={id} className="scroll-mt-20 flex min-h-16 flex-wrap items-center gap-x-3.5 gap-y-2 py-3">{body}</li>;
}
