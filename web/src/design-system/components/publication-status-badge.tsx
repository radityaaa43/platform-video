import { StatusBadge } from "@/design-system/components/status-badge";
import { publicationStatus, type PublicationStatus } from "@/lib/publication-status";

/** Where a Publication Package stands, in one badge: draft, approval, schedule, then live. `version` adds which package version it speaks of. */
export function PublicationStatusBadge({ status, version }: { status: PublicationStatus; version?: number }) {
  const { label, tone } = publicationStatus[status];
  return <StatusBadge tone={tone}>{version ? `${label}, versi ${version}` : label}</StatusBadge>;
}
