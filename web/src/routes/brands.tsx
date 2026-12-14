import { redirect, useLoaderData } from "react-router";

import { api } from "@/api/client";
import { CostLabel, hasCost } from "@/design-system/components/cost-label";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { Monogram, monogramTiles } from "@/design-system/components/monogram";
import { PageHeader } from "@/design-system/components/page-header";
import { Badge } from "@/design-system/ui/badge";
import { brandRoleLabel } from "@/messages";

export async function brandsLoader() {
  const { data, response } = await api.GET("/brands");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data.brands;
}

/** The Brands the signed-in person is assigned to: the way into their Products and SKUs. */
export function BrandsPage() {
  const brands = useLoaderData<typeof brandsLoader>();
  const tiles = monogramTiles(brands);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Brand saya" description="Brand yang ditugaskan kepada Anda. Product dan SKU tersimpan di dalam Brand." />
      {brands.length === 0 ? (
        <EmptyState title="Belum ada Brand" description="Anda belum ditugaskan ke Brand mana pun. Minta undangan kepada Agency Admin atau Account Manager." />
      ) : (
        <DataList>
          {brands.map((b) => (
            <DataListRow
              key={b.id}
              to={`/brands/${b.id}`}
              leading={<Monogram id={b.id} name={b.name} tile={tiles.get(b.id)} />}
              title={b.name}
              meta={hasCost(b.cost) ? <>{b.clientName} · <CostLabel totals={b.cost} /></> : b.clientName}
              trailing={b.roles.map((r) => (
                <Badge key={r} variant="secondary">
                  {brandRoleLabel[r]}
                </Badge>
              ))}
            />
          ))}
        </DataList>
      )}
    </div>
  );
}
