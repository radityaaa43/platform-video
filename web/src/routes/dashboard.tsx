import { Link, useRouteLoaderData } from "react-router";

import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Button } from "@/design-system/ui/button";
import type { appLoader } from "@/routes/app-layout";

/** Placeholder home: shows no figures until there is production data to count. */
export function DashboardPage() {
  // The Client list is for Agency staff; everyone else starts from their Brands.
  const staff = Boolean(useRouteLoaderData<typeof appLoader>("app")?.user.agencyRole);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Dashboard" />
      <EmptyState
        title="Belum ada aktivitas"
        description="Antrean kerja dan ringkasan produksi tampil di sini setelah ada Campaign."
        action={
          <Button variant="outline" render={<Link to={staff ? "/clients" : "/brands"} />} className="max-md:h-11">
            {staff ? "Buka daftar Client" : "Buka Brand saya"}
          </Button>
        }
      />
    </div>
  );
}
