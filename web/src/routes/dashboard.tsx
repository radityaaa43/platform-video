import { Link } from "react-router";

import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";

/** Placeholder home: shows no figures until there is production data to count. */
export function DashboardPage() {
  return (
    <div className="flex w-full flex-col gap-6">
      <h1 className="text-title">Dashboard</h1>
      <Empty>
        <EmptyHeader>
          <EmptyTitle>Belum ada aktivitas</EmptyTitle>
          <EmptyDescription>Antrean kerja dan ringkasan produksi tampil di sini setelah ada Campaign.</EmptyDescription>
        </EmptyHeader>
        <Button variant="outline" render={<Link to="/clients" />} className="max-md:h-11">
          Buka daftar Client
        </Button>
      </Empty>
    </div>
  );
}
