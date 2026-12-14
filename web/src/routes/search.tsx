import { SearchIcon } from "lucide-react";
import { Form, Link, redirect, useLoaderData, useNavigation, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
import { Field, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { Pagination, PaginationContent, PaginationItem, PaginationNext, PaginationPrevious } from "@/design-system/ui/pagination";
import { Spinner } from "@/design-system/ui/spinner";

const pageSize = 20;
const maxTerm = 100;

const typeLabel = { product: "Product", sku: "SKU", reference: "Referensi" } as const;

/** The term and page come from the URL, so a result page can be reloaded, shared and reached with Back. */
export async function searchLoader({ request }: LoaderFunctionArgs) {
  const url = new URL(request.url);
  const q = (url.searchParams.get("q") ?? "").trim();
  const offset = Math.max(0, Math.trunc(Number(url.searchParams.get("offset"))) || 0);
  if (!q) return { q, offset, page: null };
  if ([...q].length > maxTerm) return { q, offset, page: null, invalid: true };
  const { data, response } = await api.GET("/search", { params: { query: { q, limit: pageSize, offset } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return { q, offset, page: data };
}

function href(q: string, offset: number) {
  const params = new URLSearchParams({ q });
  if (offset > 0) params.set("offset", String(offset));
  return `/search?${params}`;
}

/** Products, SKUs and reference files found by name across the Brands the person is assigned to. */
export function SearchPage() {
  const { q, offset, page, ...rest } = useLoaderData<typeof searchLoader>();
  const searching = useNavigation().location?.pathname === "/search";
  const invalid = "invalid" in rest;
  const pages = page ? Math.ceil(page.total / pageSize) : 0;
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Cari" description="Cari Product, SKU, dan berkas referensi menurut nama di semua Brand Anda." />
      <Form method="get" role="search" className="flex flex-wrap items-end gap-3">
        <Field className="min-w-0 flex-1 basis-64">
          <FieldLabel htmlFor="q">Nama yang dicari</FieldLabel>
          <Input id="q" key={q} name="q" type="search" defaultValue={q} autoComplete="off" className="max-md:h-11" {...(invalid ? { "aria-invalid": true, "aria-describedby": "q-error" } : {})} />
        </Field>
        <Button type="submit" className="max-md:h-11">
          {searching ? <Spinner data-icon="inline-start" /> : <SearchIcon data-icon="inline-start" />}
          Cari
        </Button>
      </Form>
      {invalid ? (
        <p id="q-error" role="alert" className="text-sm text-destructive">
          Kata yang dicari paling banyak {maxTerm} karakter. Persingkat, lalu cari lagi.
        </p>
      ) : null}
      {page ? (
        page.total === 0 ? (
          <EmptyState title="Tidak ada hasil" description={`Tidak ada Product, SKU, atau berkas referensi bernama “${q}” di Brand Anda. Periksa ejaan, atau coba kata lain.`} />
        ) : (
          <Section title={`${page.total} hasil untuk “${q}”`}>
            <DataList>
              {page.results.map((hit) => (
                <DataListRow
                  key={`${hit.type}-${hit.id}`}
                  to={hit.type === "product" ? `/brands/${hit.brandId}/products` : `/brands/${hit.brandId}/skus/${hit.skuId}`}
                  leading={
                    <Badge variant="secondary" className="w-20 justify-center">
                      {typeLabel[hit.type]}
                    </Badge>
                  }
                  title={hit.name}
                  meta={[hit.context, hit.version ? `versi ${hit.version}` : "", hit.brandName, hit.clientName].filter(Boolean).join(" · ")}
                />
              ))}
            </DataList>
            {pages > 1 ? (
              <Pagination aria-label="Halaman hasil" className="items-center justify-between gap-3">
                <PaginationContent>
                  <PaginationItem>
                    {offset > 0 ? <PaginationPrevious className="max-md:h-11 max-md:min-w-11" render={<Link to={href(q, Math.max(0, offset - pageSize))} />} /> : null}
                  </PaginationItem>
                </PaginationContent>
                <span className="text-sm text-muted-foreground">
                  Halaman {Math.floor(offset / pageSize) + 1} dari {pages}
                </span>
                <PaginationContent>
                  <PaginationItem>
                    {offset + pageSize < page.total ? <PaginationNext className="max-md:h-11 max-md:min-w-11" render={<Link to={href(q, offset + pageSize)} />} /> : null}
                  </PaginationItem>
                </PaginationContent>
              </Pagination>
            ) : null}
          </Section>
        )
      ) : null}
    </div>
  );
}
