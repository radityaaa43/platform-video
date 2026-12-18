import { useEffect, useState } from "react";
import { Link } from "react-router";

import { api } from "@/api/client";
import { EmptyState } from "@/design-system/components/empty-state";
import { Button } from "@/design-system/ui/button";
import { AssignmentDialog } from "@/routes/assignment-dialog";
import type { brandLoader } from "@/routes/brand";

type Members = Awaited<ReturnType<typeof brandLoader>>;

/**
 * What an Agency Admin sees on a Brand's work page when they hold no Brand Assignment there: the page answers 404, but the Brand
 * exists, so say that and offer the self-assignment. `fallback` is the plain not-found page, for a Brand that does not exist.
 */
export function UnassignedBrand({ brandId, email, fallback }: { brandId: number; email: string; fallback: React.ReactNode }) {
  // undefined while asking; null when the Brand is not there to assign to.
  const [brand, setBrand] = useState<Members | null>();
  useEffect(() => {
    let stale = false;
    void api
      .GET("/brands/{brandId}/members", { params: { path: { brandId } } })
      .then(({ data }) => data ?? null, () => null) // a failed request is the plain not-found page, never a blank one
      .then((found) => {
        if (!stale) setBrand(found);
      });
    return () => {
      stale = true;
    };
  }, [brandId]);
  if (brand === undefined) return null;
  if (brand === null) return fallback;
  return (
    <EmptyState
      title="Anda belum ditugaskan ke Brand ini"
      description={`Agency Admin tidak otomatis melihat material ${brand.brand.name}. Tetapkan diri Anda dengan satu peran untuk membukanya.`}
      action={
        <div className="flex flex-wrap justify-center gap-2">
          <AssignmentDialog
            roles={brand.invitableRoles.filter((r) => r !== "account_manager")}
            brandName={brand.brand.name}
            action={`/clients/${brand.brand.clientId}/brands/${brand.brand.id}`}
            self={{ email }}
          />
          {/* An Agency Admin may read any Brand's report without an assignment (ADR-0008 amendment). */}
          <Button variant="outline" className="max-md:h-11" render={<Link to={`/brands/${brandId}/performance-report`} />}>
            Lihat Performance Report
          </Button>
        </div>
      }
    />
  );
}
