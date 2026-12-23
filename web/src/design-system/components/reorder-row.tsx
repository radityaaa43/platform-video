import { ChevronDownIcon, ChevronUpIcon } from "lucide-react";

import { Button } from "@/design-system/ui/button";
import { cn } from "@/lib/utils";

type Props = {
  /** The row's element id, so a link such as a gate checklist can point at it and a page can move the focus to it. */
  id?: string;
  /** The row's place in the list, counted from 1; shown before the title. */
  position: number;
  count: number;
  title: React.ReactNode;
  meta?: React.ReactNode;
  /** Badges and figures aligned to the end. */
  trailing?: React.ReactNode;
  /** Other row actions, such as Ubah, Duplikat and Hapus. */
  actions?: React.ReactNode;
  /** Names the row in the move buttons' labels: "Naikkan Hook". */
  label: string;
  /** Called with -1 to move up and 1 to move down. Leave it out and the row has no move buttons. */
  onMove?: (direction: -1 | 1) => void;
  disabled?: boolean;
};

/**
 * One row of an ordered list that can be reordered. Dragging is not offered: the up and down buttons are the way to
 * move a row, so a keyboard or a single pointer press does everything (WCAG 2.5.7).
 */
export function ReorderRow({ id, position, count, title, meta, trailing, actions, label, onMove, disabled }: Props) {
  const move = "max-md:size-11";
  return (
    <li id={id} tabIndex={-1} className="flex min-h-16 scroll-mt-20 flex-wrap items-center gap-x-3.5 gap-y-2 py-3">
      <span aria-hidden="true" className="flex size-8 shrink-0 items-center justify-center rounded-full bg-muted text-sm font-bold tabular-nums">
        {position}
      </span>
      <span className="flex min-w-0 flex-1 flex-col max-md:basis-[calc(100%-3rem)]">
        <span className="break-words font-semibold">{title}</span>
        {meta ? <span className="text-meta text-muted-foreground">{meta}</span> : null}
      </span>
      {trailing ? <span className="flex flex-wrap items-center gap-2 text-meta text-muted-foreground">{trailing}</span> : null}
      <span className={cn("flex items-center gap-1 max-md:basis-full")}>
        {onMove ? (
          <>
            <Button variant="ghost" size="icon-sm" className={move} disabled={disabled || position === 1} onClick={() => onMove(-1)} aria-label={`Naikkan ${label}`}>
              <ChevronUpIcon />
            </Button>
            <Button variant="ghost" size="icon-sm" className={move} disabled={disabled || position === count} onClick={() => onMove(1)} aria-label={`Turunkan ${label}`}>
              <ChevronDownIcon />
            </Button>
          </>
        ) : null}
        {actions}
      </span>
    </li>
  );
}
