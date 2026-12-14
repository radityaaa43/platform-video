import { BellIcon } from "lucide-react";
import { Link } from "react-router";

import { Button } from "@/design-system/ui/button";
import { Popover, PopoverContent, PopoverHeader, PopoverTitle, PopoverTrigger } from "@/design-system/ui/popover";
import { cn } from "@/lib/utils";

export type NotificationItem = { id: number; title: string; detail: string; createdAt: string; to: string; read: boolean };

const when = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

/** The in-app inbox: a bell in the top bar with the unread count, opening the newest notifications. Each one links to the page it is about. */
export function NotificationBell({ items, unread, onSelect }: { items: NotificationItem[]; unread: number; onSelect?: (item: NotificationItem) => void }) {
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="ghost" size="icon" className="relative max-md:size-11" aria-label={unread > 0 ? `Notifikasi, ${unread} belum dibaca` : "Notifikasi"} />}>
        <BellIcon aria-hidden="true" />
        {unread > 0 ? (
          <span aria-hidden="true" className="absolute top-0.5 right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[0.6875rem] leading-none font-bold text-primary-foreground tabular-nums">
            {unread > 9 ? "9+" : unread}
          </span>
        ) : null}
      </PopoverTrigger>
      <PopoverContent align="end" className="w-[min(22rem,calc(100vw-1.5rem))]">
        <PopoverHeader>
          <PopoverTitle>Notifikasi</PopoverTitle>
        </PopoverHeader>
        {items.length === 0 ? (
          <p className="px-1 pb-1 text-meta text-muted-foreground">Belum ada notifikasi.</p>
        ) : (
          <ul className="flex max-h-80 flex-col overflow-auto">
            {items.map((n) => (
              <li key={n.id}>
                <Link
                  to={n.to}
                  onClick={() => onSelect?.(n)}
                  className="flex flex-col gap-0.5 rounded-md px-2 py-2 outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring max-md:min-h-11"
                >
                  <span className={cn("flex items-center gap-2", n.read ? "text-muted-foreground" : "font-semibold")}>
                    {n.read ? null : <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-primary" />}
                    {n.title}
                    {n.read ? null : <span className="sr-only">(belum dibaca)</span>}
                  </span>
                  <span className="text-meta text-muted-foreground">{n.detail}</span>
                  <time dateTime={n.createdAt} className="text-meta text-muted-foreground">
                    {when.format(new Date(n.createdAt))}
                  </time>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </PopoverContent>
    </Popover>
  );
}
