import { PlusIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { CostLabel, hasCost } from "@/design-system/components/cost-label";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { Monogram, monogramTiles } from "@/design-system/components/monogram";
import { PageHeader } from "@/design-system/components/page-header";
import { Button } from "@/design-system/ui/button";
import { toast } from "@/design-system/ui/sonner";
import { invalidNameResult, nameFailure, NameDialog, readName, type NameResult } from "@/routes/name-dialog";

export async function clientsLoader() {
  const { data, response } = await api.GET("/clients");
  if (response.status === 401) throw redirect("/login");
  if (response.status === 403) throw redirect("/brands"); // no Agency-level role: Brands are the way in
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** A saved Client opens on its own page, where its Brands are added. */
export async function clientsAction({ request }: ActionFunctionArgs): Promise<NameResult | Response> {
  const name = readName(await request.formData());
  if (!name) return invalidNameResult;
  const { data, error, response } = await api.POST("/clients", { body: { name } });
  if (response.status === 401) throw redirect("/login");
  if (!data) return nameFailure(error?.error);
  toast("Client tersimpan.");
  return redirect(`/clients/${data.id}`);
}

export function ClientsPage() {
  const { clients } = useLoaderData<typeof clientsLoader>();
  const tiles = monogramTiles(clients);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        title="Client"
        description="Setiap Client punya satu atau beberapa Brand. Material produksi tersimpan di Brand, bukan di Client."
        actions={
          <NameDialog
            title="Tambah Client"
            description="Beri nama Client. Brand ditambahkan setelah Client tersimpan."
            label="Nama Client"
            submitLabel="Simpan Client"
            trigger={
              <Button className="max-md:h-11">
                <PlusIcon data-icon="inline-start" />
                Tambah Client
              </Button>
            }
          />
        }
      />
      {clients.length === 0 ? (
        <EmptyState title="Belum ada Client" description="Client yang Anda tambahkan akan tampil di sini." />
      ) : (
        <DataList>
          {clients.map((c) => (
            <DataListRow key={c.id} to={`/clients/${c.id}`} leading={<Monogram id={c.id} name={c.name} tile={tiles.get(c.id)} />} title={c.name} trailing={<><span>{`${c.brandCount} Brand`}</span>{hasCost(c.cost) ? <CostLabel totals={c.cost} /> : null}</>} />
          ))}
        </DataList>
      )}
    </div>
  );
}
