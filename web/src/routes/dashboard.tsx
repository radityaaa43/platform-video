import { Link } from "react-router";

import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Button } from "@/design-system/ui/button";

/** Placeholder home: shows no figures until there is production data to count. */
export function DashboardPage() {
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Dashboard" />
      <EmptyState
        title="Belum ada aktivitas"
        description="Antrean kerja dan ringkasan produksi tampil di sini setelah ada Campaign."
        action={
          <Button variant="outline" render={<Link to="/clients" />} className="max-md:h-11">
            Buka daftar Client
          </Button>
        }
      />
    </div>
  );
}
