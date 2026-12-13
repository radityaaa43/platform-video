import { ChevronRightIcon } from "lucide-react";
import { Link, redirect, useLoaderData } from "react-router";

import { api } from "@/api/client";
import { Monogram } from "@/components/monogram";
import { Badge } from "@/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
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
  return (
    <div className="flex w-full max-w-5xl flex-col gap-6">
      <div className="flex flex-col gap-1">
        <h1 className="text-title font-semibold">Brand saya</h1>
        <p className="text-muted-foreground">Brand yang ditugaskan kepada Anda. Product dan SKU tersimpan di dalam Brand.</p>
      </div>
      {brands.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Belum ada Brand</EmptyTitle>
            <EmptyDescription>Anda belum ditugaskan ke Brand mana pun. Minta undangan kepada Agency Admin atau Account Manager.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y rounded-container border bg-card">
          {brands.map((b) => (
            <li key={b.id}>
              <Link
                to={`/brands/${b.id}/products`}
                className="flex min-h-14 flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3 hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset"
              >
                <Monogram id={b.id} name={b.name} />
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate font-medium">{b.name}</span>
                  <span className="truncate text-sm text-muted-foreground">{b.clientName}</span>
                </span>
                <span className="flex flex-wrap gap-1">
                  {b.roles.map((r) => (
                    <Badge key={r} variant="secondary">
                      {brandRoleLabel[r]}
                    </Badge>
                  ))}
                </span>
                <ChevronRightIcon className="size-4 text-muted-foreground" aria-hidden="true" />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
