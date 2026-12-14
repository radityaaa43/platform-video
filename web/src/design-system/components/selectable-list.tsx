import { useId, useRef } from "react";

import { cn } from "@/lib/utils";

type Item = {
  id: number;
  title: React.ReactNode;
  /** A second line under the title. */
  meta?: React.ReactNode;
  /** A badge or short fact, aligned to the end. */
  trailing?: React.ReactNode;
};

type Props = {
  /** Names the list for assistive technology. */
  label: string;
  items: Item[];
  selectedId: number | undefined;
  /** Called as the selection moves: by click, by the arrow keys or j and k. The detail beside the list follows it. */
  onSelect: (id: number) => void;
  /** Called on Enter: the reviewer is done choosing and moves on to the detail. */
  onOpen?: (id: number) => void;
  /** The keys, in words, shown under the list and read with it. */
  hint?: string;
  className?: string;
};

/**
 * A list of objects whose selected one is shown beside it (a review queue). The selection follows the keyboard focus:
 * ArrowDown or j go to the next, ArrowUp or k to the previous, Home and End to the ends, Enter opens. One tab stop, on the
 * selected row, with the focus ring on it.
 */
export function SelectableList({ label, items, selectedId, onSelect, onOpen, hint, className }: Props) {
  const hintId = useId();
  const rows = useRef(new Map<number, HTMLLIElement>());
  const current = items.find((i) => i.id === selectedId) ?? items[0];

  const go = (index: number) => {
    const next = items[Math.min(items.length - 1, Math.max(0, index))];
    if (!next) return;
    onSelect(next.id);
    rows.current.get(next.id)?.focus();
  };
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.altKey || e.ctrlKey || e.metaKey || !current) return;
    const at = items.indexOf(current);
    const moves: Record<string, () => void> = {
      ArrowDown: () => go(at + 1),
      j: () => go(at + 1),
      ArrowUp: () => go(at - 1),
      k: () => go(at - 1),
      Home: () => go(0),
      End: () => go(items.length - 1),
      Enter: () => onOpen?.(current.id),
    };
    const move = moves[e.key];
    if (!move) return;
    e.preventDefault();
    move();
  };

  return (
    <div className={cn("flex flex-col gap-2", className)}>
      <ul role="listbox" aria-label={label} aria-describedby={hint ? hintId : undefined} onKeyDown={onKeyDown} className="flex flex-col gap-1">
        {items.map((item) => {
          const selected = item.id === current?.id;
          return (
            <li
              key={item.id}
              ref={(el) => {
                if (el) rows.current.set(item.id, el);
                else rows.current.delete(item.id);
              }}
              role="option"
              aria-selected={selected}
              tabIndex={selected ? 0 : -1}
              onClick={() => onSelect(item.id)}
              className="flex min-h-14 cursor-pointer items-center gap-3 rounded-lg border border-transparent px-3 py-2.5 outline-none transition-colors hover:bg-muted focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-primary-soft aria-selected:bg-primary-soft"
            >
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate font-semibold">{item.title}</span>
                {item.meta ? <span className="truncate text-meta text-muted-foreground">{item.meta}</span> : null}
              </span>
              {item.trailing ? <span className="shrink-0 text-meta text-muted-foreground">{item.trailing}</span> : null}
            </li>
          );
        })}
      </ul>
      {hint ? (
        <p id={hintId} className="px-1 text-meta text-muted-foreground">
          {hint}
        </p>
      ) : null}
    </div>
  );
}
