import { PlusIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { Monogram } from "@/design-system/components/monogram";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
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
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: "/brands", label: "Brand saya" }}
        leading={<Monogram id={brand.id} name={brand.name} className="size-14 rounded-xl text-lg" />}
        title={brand.name}
        description={
          canManage
            ? "Product adalah lini produk; SKU adalah varian yang dijual, dengan referensinya sendiri."
            : "Anda hanya bisa melihat Product dan SKU di Brand ini."
        }
        actions={
          canManage ? (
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
          ) : undefined
        }
      />

      {products.length === 0 ? (
        <EmptyState
          title="Belum ada Product"
          description={canManage ? "Product yang Anda tambahkan akan tampil di sini, lengkap dengan SKU-nya." : "Product yang ditambahkan Editor akan tampil di sini."}
        />
      ) : (
        <div className="flex flex-col gap-8">
          {products.map((p) => (
            <Section
              key={p.id}
              title={p.name}
              action={
                <div className="flex items-center gap-2">
                  <Badge variant="secondary">{p.skus.length} SKU</Badge>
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
              }
            >
              {p.skus.length === 0 ? (
                <p className="text-sm text-muted-foreground">Belum ada SKU di Product ini.</p>
              ) : (
                <DataList>
                  {p.skus.map((k) => (
                    <DataListRow key={k.id} to={`/brands/${brand.id}/skus/${k.id}`} title={k.name} />
                  ))}
                </DataList>
              )}
            </Section>
          ))}
        </div>
      )}
    </div>
  );
}
