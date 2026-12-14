import { cn } from "@/lib/utils";

/** The Studio mark: a frame with a play triangle. Takes its color from the surrounding text. */
export function StudioMark({ className }: { className?: string }) {
  return (
    <span className={cn("flex items-center gap-2.5 text-base font-bold tracking-tight", className)}>
      <svg width="28" height="28" viewBox="0 0 32 32" aria-hidden="true">
        <rect width="32" height="32" rx="8" fill="currentColor" />
        <rect x="7" y="9" width="18" height="14" rx="2.5" fill="none" stroke="var(--sidebar)" strokeWidth="2" />
        <path d="M14 13.2v5.6l4.6-2.8z" fill="var(--sidebar)" />
      </svg>
      Studio
    </span>
  );
}
