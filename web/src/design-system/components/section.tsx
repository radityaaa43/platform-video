import { useId } from "react";

import { cn } from "@/lib/utils";

/** A titled block of a page. The heading sits close to its content and far from the block above. */
export function Section({ title, action, children, className }: { title: string; action?: React.ReactNode; children: React.ReactNode; className?: string }) {
  const id = useId();
  return (
    <section aria-labelledby={id} className={cn("flex flex-col gap-3", className)}>
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <h2 id={id} className="text-section">
          {title}
        </h2>
        {action}
      </div>
      {children}
    </section>
  );
}
