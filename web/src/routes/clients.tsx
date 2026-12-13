import { ChevronRightIcon, PlusIcon } from "lucide-react";
import { Link, redirect, useLoaderData, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { Monogram } from "@/components/monogram";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { invalidNameResult, nameFailure, NameDialog, readName, type NameResult } from "@/routes/name-dialog";

export async function clientsLoader() {
  const { data, response } = await api.GET("/clients");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data.clients;
}

export async function clientsAction({ request }: ActionFunctionArgs): Promise<NameResult> {
  const name = readName(await request.formData());
  if (!name) return invalidNameResult;
  const { error, response } = await api.POST("/clients", { body: { name } });
  if (response.status === 401) throw redirect("/login");
  return error ? nameFailure(error.error) : { ok: true };
}

export function ClientsPage() {
  const clients = useLoaderData<typeof clientsLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-col gap-1.5">
          <h1 className="text-title">Client</h1>
          <p className="max-w-[70ch] text-muted-foreground">Setiap Client punya satu atau beberapa Brand. Material produksi tersimpan di Brand, bukan di Client.</p>
        </div>
        <NameDialog
          title="Tambah Client"
          description="Beri nama Client. Brand ditambahkan setelah Client tersimpan."
          label="Nama Client"
          submitLabel="Simpan Client"
          savedMessage="Client tersimpan."
          trigger={
            <Button className="max-md:h-11">
              <PlusIcon data-icon="inline-start" />
              Tambah Client
            </Button>
          }
        />
      </div>
      {clients.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>Belum ada Client</EmptyTitle>
            <EmptyDescription>Client yang Anda tambahkan akan tampil di sini.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y border-y">
          {clients.map((c) => (
            <li key={c.id}>
              <Link to={`/clients/${c.id}`} className="-mx-3 flex min-h-16 items-center gap-3.5 rounded-lg px-3 py-3 transition-colors hover:bg-muted">
                <Monogram id={c.id} name={c.name} />
                <span className="min-w-0 flex-1 truncate font-semibold">{c.name}</span>
                <span className="text-meta text-muted-foreground">{c.brandCount} Brand</span>
                <ChevronRightIcon className="size-4 text-muted-foreground" aria-hidden="true" />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
