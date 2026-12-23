import { StatusBadge } from "@/design-system/components/status-badge";

/** Fills the frame of a picture or player whose file is gone (Purged), so the item keeps its place and says why it shows nothing. */
export function PurgedMedia() {
  return (
    <div className="absolute inset-0 grid place-items-center p-2 text-center">
      <StatusBadge tone="neutral">Media sudah dihapus permanen</StatusBadge>
    </div>
  );
}
