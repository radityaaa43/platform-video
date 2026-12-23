import { money } from "@/lib/format";

/** Cost in micro-USD as the API sends it. Only an Agency Admin receives a total (ADR 0013). */
export type CostTotals = { estimatedMicros: number; actualMicros: number };

/** Whether a total has anything to show. Lists show no cost text at all for a zero total; only detail tiles show US$0,00. */
export const hasCost = (t: CostTotals | undefined): t is CostTotals => !!t && (t.estimatedMicros > 0 || t.actualMicros > 0);

/** A cost total as quiet secondary text: the actual cost, with the estimate for the title and screen readers. Renders nothing for a zero total. Costs are information, never a gate. */
export function CostLabel({ totals, label = "Biaya" }: { totals: CostTotals; label?: string }) {
  if (!hasCost(totals)) return null;
  const estimate = `perkiraan ${money(totals.estimatedMicros)}`;
  return (
    <span className="tabular-nums" title={estimate}>
      {`${label} ${money(totals.actualMicros)}`}
      <span className="sr-only">{`, ${estimate}`}</span>
    </span>
  );
}
