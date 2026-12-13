import { Badge } from "@/design-system/ui/badge";

/** Workflow state, never decoration: info is current, waiting needs someone, pass and fail are QC or Approval outcomes. */
export type Tone = "info" | "waiting" | "pass" | "fail" | "neutral";

export const toneVariant = { info: "default", waiting: "warning", pass: "success", fail: "destructive", neutral: "secondary" } as const;

/** A status in words, with a dot in the status hue. The label is the source of truth; the hue only supports it. */
export function StatusBadge({ tone = "neutral", children }: { tone?: Tone; children: React.ReactNode }) {
  return (
    <Badge variant={toneVariant[tone]}>
      <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />
      {children}
    </Badge>
  );
}
