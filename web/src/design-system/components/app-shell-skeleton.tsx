import { cn } from "cn";

import { Skeleton } from "@/design-system/ui/skeleton";

/** The signed-in frame as grey blocks, for the first load, before the session says who is signed in. Same proportions as AppShell. */
export function AppShellSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy="true" className={cn("flex h-svh overflow-hidden bg-sidebar", className)}>
      <p role="status" className="sr-only">
        Memuat
      </p>
      <div className="hidden w-[15.5rem] shrink-0 flex-col gap-2 px-4 pt-5 md:flex">
        <Skeleton className="mb-4 h-7 w-28" />
        {[0, 1, 2, 3, 4].map((i) => (
          <Skeleton key={i} className="h-8 w-full" />
        ))}
      </div>
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-14 shrink-0 items-center px-4">
          <Skeleton className="h-4 w-40" />
        </div>
        <div className="flex flex-1 flex-col gap-6 overflow-hidden border bg-background p-4 max-md:rounded-t-xl max-md:border-b-0 md:mr-2 md:mb-2 md:rounded-xl md:p-8">
          <div className="flex flex-col gap-2">
            <Skeleton className="h-8 w-48" />
            <Skeleton className="h-4 w-80 max-w-full" />
          </div>
          <div className="flex flex-col gap-3">
            {[0, 1, 2, 3].map((i) => (
              <Skeleton key={i} className="h-14 w-full" />
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
