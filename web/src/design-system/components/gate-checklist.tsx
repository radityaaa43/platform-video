import { CircleCheckIcon, CircleIcon } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";

type Detail = {
  key: string | number;
  text: React.ReactNode;
  /** An in-page link ("#shot-4") to where the person fixes it; leave it out for a finding about the whole page. */
  to?: string;
  /** Names the link's target: "Ke Shot 4". */
  toLabel?: string;
};

type Item = {
  key: string | number;
  /** The condition, worded as something that holds: "Total durasi sama dengan target". */
  text: string;
  done: boolean;
  /** What is unmet under it, one finding per line; only shown while the condition is not done. */
  details?: Detail[];
};

/**
 * The conditions a lock or another gate waits for, as a progress list a person works through ("2 dari 6 selesai").
 * It stays neutral until a gate attempt has failed: only then is it a red alert.
 */
export function GateChecklist({ title, items, failed = false }: { title: string; items: Item[]; failed?: boolean }) {
  const done = items.filter((i) => i.done).length;
  return (
    <Alert variant={failed ? "destructive" : "default"} role={failed ? "alert" : "group"} aria-label={title}>
      <AlertTitle className="flex flex-wrap items-baseline justify-between gap-x-4">
        <span>{title}</span>
        <span className="font-normal">
          {done} dari {items.length} selesai
        </span>
      </AlertTitle>
      <AlertDescription>
        <ul className="mt-2 flex flex-col gap-2">
          {items.map((item) => (
            <li key={item.key}>
              <span className="flex items-start gap-2">
                {item.done ? <CircleCheckIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0" /> : <CircleIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0" />}
                <span className={item.done ? (failed ? undefined : "text-muted-foreground") : failed ? "font-medium" : "font-medium text-foreground"}>
                  {item.text}
                  <span className="sr-only">{item.done ? ", selesai" : ", belum"}</span>
                </span>
              </span>
              {!item.done && item.details?.length ? (
                <ul className="mt-1 flex list-disc flex-col gap-1 pl-10 font-normal">
                  {item.details.map((d) => (
                    <li key={d.key}>
                      {d.text}
                      {d.to ? (
                        <>
                          {" "}
                          <a href={d.to} className="font-medium underline underline-offset-4 max-md:inline-block max-md:py-2">
                            {d.toLabel ?? "Buka"}
                          </a>
                        </>
                      ) : null}
                    </li>
                  ))}
                </ul>
              ) : null}
            </li>
          ))}
        </ul>
      </AlertDescription>
    </Alert>
  );
}
