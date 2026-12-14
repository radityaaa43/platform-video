import { money } from "@/lib/money";

/** Cost in micro-USD as the API sends it. Only Agency staff receive it (ADR 0013). */
export type CostTotals = { estimatedMicros: number; actualMicros: number };

/** A cost total as quiet secondary text: the actual cost, with the estimate for the title and screen readers. Costs are information, never a gate. */
export function CostLabel({ totals, label = "Biaya" }: { totals: CostTotals; label?: string }) {
  const estimate = `perkiraan ${money(totals.estimatedMicros)}`;
  return (
    <span className="tabular-nums" title={estimate}>
      {`${label} ${money(totals.actualMicros)}`}
      <span className="sr-only">{`, ${estimate}`}</span>
    </span>
  );
}
