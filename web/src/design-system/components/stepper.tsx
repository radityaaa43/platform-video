import { CheckIcon } from "lucide-react";

import { cn } from "@/lib/utils";

type Step = { id: string; label: string };

/**
 * The steps of a short guided form and where the person is: done steps show a check, the current one is filled, the
 * rest are outlined. It only shows progress; the form moves the person with its own buttons. On a narrow screen only
 * the current step keeps its visible name, the others stay readable to assistive technology.
 */
export function Stepper({ steps, current, label, className }: { steps: Step[]; current: number; label: string; className?: string }) {
  return (
    <ol aria-label={label} className={cn("flex items-center gap-2", className)}>
      {steps.map((step, i) => {
        const done = i < current;
        const here = i === current;
        return (
          <li key={step.id} aria-current={here ? "step" : undefined} className={cn("flex items-center gap-2 text-meta", i < steps.length - 1 && "flex-1", here ? "font-semibold" : "text-muted-foreground")}>
            <span
              aria-hidden="true"
              className={cn("flex size-6 shrink-0 items-center justify-center rounded-full border text-xs font-semibold", (done || here) && "border-primary bg-primary text-primary-foreground")}
            >
              {done ? <CheckIcon className="size-3.5" /> : i + 1}
            </span>
            <span className={cn(!here && "max-sm:sr-only")}>
              {step.label}
              <span className="sr-only">{done ? ", selesai" : here ? ", langkah saat ini" : ""}</span>
            </span>
            {i < steps.length - 1 ? <span aria-hidden="true" className={cn("h-px min-w-3 flex-1", done ? "bg-primary" : "bg-border")} /> : null}
          </li>
        );
      })}
    </ol>
  );
}
