import { CheckIcon } from "lucide-react";

import { cn } from "@/lib/utils";

type Stage = { key: string; label: string; state: "done" | "current" | "upcoming" };

const stateText = { done: "Selesai", current: "Sekarang", upcoming: "Belum" } as const;
const bar = { done: "bg-success", current: "bg-primary", upcoming: "bg-border-strong" } as const;

/** Where one object stands on its journey, stage by stage, and the one next step. The strip only reports; the page's own tabs navigate. */
export function StageStrip({
  stages,
  label = "Tahap",
  next,
}: {
  /** The stages in order. Leave it out for a role that cannot see them and show the next step alone. */
  stages?: Stage[];
  /** Names the list: "Tahap Variant". */
  label?: string;
  /** The one thing to do now: a `title`, a `detail` line and at most one `action` (a Button link). */
  next: { title: string; detail: string; action?: React.ReactNode };
}) {
  return (
    <section aria-label="Langkah berikutnya" className="flex flex-col gap-4 rounded-lg bg-muted px-3 py-3.5 sm:px-4">
      {stages ? (
        <ol aria-label={label} className="grid auto-cols-fr grid-flow-col gap-1.5 sm:gap-3">
          {stages.map((s) => (
            <li key={s.key} aria-current={s.state === "current" ? "step" : undefined} className="flex min-w-0 flex-col gap-1.5">
              <span aria-hidden="true" className={cn("h-1 rounded-full", bar[s.state])} />
              <span className={cn("text-xs font-medium sm:text-sm", s.state === "upcoming" ? "text-muted-foreground" : "text-foreground")}>{s.label}</span>
              <span className="flex items-center gap-1 text-xs text-muted-foreground sm:text-meta">
                {s.state === "done" ? <CheckIcon aria-hidden="true" className="size-3.5 shrink-0" /> : null}
                {stateText[s.state]}
              </span>
            </li>
          ))}
        </ol>
      ) : null}
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
        <div className="flex min-w-0 flex-col gap-0.5">
          <p className="text-meta text-muted-foreground">Langkah berikutnya</p>
          <p className="font-semibold">{next.title}</p>
          <p className="max-w-[70ch] text-muted-foreground">{next.detail}</p>
        </div>
        {next.action}
      </div>
    </section>
  );
}
