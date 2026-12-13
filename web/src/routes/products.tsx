import { ChevronLeftIcon, PlusIcon } from "lucide-react";
import { Link, redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { Monogram } from "@/components/monogram";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { invalidNameResult, nameFailure, NameDialog, readName, type NameResult } from "@/routes/name-dialog";

export async function productsLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/products", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The form's `intent` says which request this is: add a Product, or add a SKU to the Product in `productId`. */
export async function productsAction({ params, request }: ActionFunctionArgs): Promise<NameResult> {
  const form = await request.formData();
  const name = readName(form);
  if (!name) return invalidNameResult;
  const brandId = Number(params.brandId);
  const { error, response } =
    form.get("intent") === "sku"
      ? await api.POST("/brands/{brandId}/products/{productId}/skus", { params: { path: { brandId, productId: Number(form.get("productId")) } }, body: { name } })
      : await api.POST("/brands/{brandId}/products", { params: { path: { brandId } }, body: { name } });
  if (response.status === 401) throw redirect("/login");
  return error ? nameFailure(error.error) : { ok: true };
}

/** A Brand's Products with their SKUs. Without `canManage` the page is read-only: no change control is rendered. */
export function ProductsPage() {
  const { brand, canManage, products } = useLoaderData<typeof productsLoader>();
  return (
    <div className="flex w-full max-w-5xl flex-col gap-6">
      <Link to="/brands" className="flex items-center gap-1 self-start text-sm font-medium text-primary underline-offset-4 hover:underline max-md:min-h-11">
        <ChevronLeftIcon className="size-4" aria-hidden="true" />
        Brand saya
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex min-w-0 items-center gap-4">
          <Monogram id={brand.id} name={brand.name} className="size-14 rounded-xl text-lg" />
          <div className="flex min-w-0 flex-col gap-1">
            <h1 className="text-title font-semibold break-words">{brand.name}</h1>
            <p className="text-muted-foreground">
              {canManage
                ? "Product adalah lini produk; SKU adalah varian yang dijual, dengan referensinya sendiri."
                : "Anda hanya bisa melihat Product dan SKU di Brand ini."}
            </p>
          </div>
        </div>
        {canManage ? (
          <NameDialog
            title="Tambah Product"
            description={`Product baru dibuat di ${brand.name}. SKU ditambahkan setelah Product tersimpan.`}
            label="Nama Product"
            submitLabel="Simpan Product"
            hidden={{ intent: "product" }}
            trigger={
              <Button className="max-md:h-11">
                <PlusIcon data-icon="inline-start" />
                Tambah Product
              </Button>
            }
          />
        ) : null}
      </div>

      {products.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Belum ada Product</EmptyTitle>
            <EmptyDescription>
              {canManage ? "Product yang Anda tambahkan akan tampil di sini, lengkap dengan SKU-nya." : "Product yang ditambahkan Editor akan tampil di sini."}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col gap-4">
          {products.map((p) => (
            <li key={p.id} className="flex flex-col rounded-container border bg-card">
              <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b p-4">
                <div className="flex min-w-0 items-center gap-2">
                  <h2 className="text-lg font-semibold break-words">{p.name}</h2>
                  <Badge variant="secondary">{p.skus.length} SKU</Badge>
                </div>
                {canManage ? (
                  <NameDialog
                    title="Tambah SKU"
                    description={`SKU baru dibuat di bawah ${p.name}.`}
                    label="Nama SKU"
                    submitLabel="Simpan SKU"
                    hidden={{ intent: "sku", productId: String(p.id) }}
                    trigger={
                      <Button variant="outline" size="sm" aria-label={`Tambah SKU untuk ${p.name}`} className="max-md:h-11">
                        <PlusIcon data-icon="inline-start" />
                        Tambah SKU
                      </Button>
                    }
                  />
                ) : null}
              </div>
              {p.skus.length === 0 ? (
                <p className="p-4 text-sm text-muted-foreground">Belum ada SKU di Product ini.</p>
              ) : (
                <ul className="flex flex-col divide-y">
                  {p.skus.map((k) => (
                    <li key={k.id}>
                      <Link
                        to={`/brands/${brand.id}/skus/${k.id}`}
                        className="block p-4 font-medium break-words underline-offset-4 hover:underline focus-visible:underline max-md:min-h-11"
                      >
                        {k.name}
                      </Link>
                    </li>
                  ))}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
