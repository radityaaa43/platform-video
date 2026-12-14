import { CheckCheckIcon } from "lucide-react";
import { useId } from "react";

import { DataList, DataListRow } from "@/design-system/components/data-list";
import { Button } from "@/design-system/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/design-system/ui/toggle-group";

type Verdict = "PASS" | "FAIL";

/** The critical aspects of a QC gate, each with a Lulus / Gagal choice and a shortcut that passes them all: Take QC and Final Video QC. */
export function AspectList<K extends string>({
  aspects,
  judgement,
  onChange,
  allPassBlocked,
}: {
  aspects: readonly { key: K; label: string; hint: string }[];
  judgement: Partial<Record<K, Verdict>>;
  onChange: (judgement: Partial<Record<K, Verdict>>) => void;
  /** Why "Semua lulus" is off, shown beside it; leave it out and the shortcut works. */
  allPassBlocked?: string;
}) {
  // Two lists on one page (Take QC and Final Video QC) share aspect keys, so each list prefixes its own ids.
  const prefix = useId();
  const set = (key: K, value: Verdict | undefined) => onChange({ ...judgement, [key]: value });
  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">Aspek kritis</h3>
        <Button type="button" variant="outline" size="sm" disabled={!!allPassBlocked} aria-describedby={allPassBlocked ? `${prefix}-blocked` : undefined} onClick={() => onChange(Object.fromEntries(aspects.map((a) => [a.key, "PASS"])) as Partial<Record<K, Verdict>>)}>
          <CheckCheckIcon data-icon="inline-start" />
          Semua lulus
        </Button>
      </div>
      {allPassBlocked ? (
        <p id={`${prefix}-blocked`} className="text-meta text-muted-foreground">
          {allPassBlocked}
        </p>
      ) : null}
      <DataList>
        {aspects.map((a) => (
          <DataListRow
            key={a.key}
            title={<span id={`${prefix}-${a.key}`}>{a.label}</span>}
            meta={a.hint}
            trailing={
              <ToggleGroup aria-labelledby={`${prefix}-${a.key}`} value={judgement[a.key] ? [judgement[a.key]!] : []} onValueChange={(v) => set(a.key, v[0] as Verdict | undefined)} className="text-foreground">
                <ToggleGroupItem value="PASS" variant="pass" className="max-md:h-11" aria-label={`${a.label}: lulus`}>
                  Lulus
                </ToggleGroupItem>
                <ToggleGroupItem value="FAIL" variant="fail" className="max-md:h-11" aria-label={`${a.label}: gagal`}>
                  Gagal
                </ToggleGroupItem>
              </ToggleGroup>
            }
          />
        ))}
      </DataList>
    </div>
  );
}
