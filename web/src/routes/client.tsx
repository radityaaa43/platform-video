import { ChevronLeftIcon, ChevronRightIcon, PencilIcon, PlusIcon } from "lucide-react";
import { Link, redirect, useRouteLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { Monogram } from "@/components/monogram";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import type { appLoader } from "@/routes/app-layout";
import { invalidNameResult, nameFailure, NameDialog, readName, type NameResult } from "@/routes/name-dialog";

export async function clientLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/clients/{clientId}", { params: { path: { clientId: Number(params.clientId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The form's `intent` says which request this is: rename the Client or add a Brand to it. */
export async function clientAction({ params, request }: ActionFunctionArgs): Promise<NameResult> {
  const form = await request.formData();
  const name = readName(form);
  if (!name) return invalidNameResult;
  const path = { clientId: Number(params.clientId) };
  const { error, response } =
    form.get("intent") === "rename"
      ? await api.PATCH("/clients/{clientId}", { params: { path }, body: { name } })
      : await api.POST("/clients/{clientId}/brands", { params: { path }, body: { name } });
  if (response.status === 401) throw redirect("/login");
  return error ? nameFailure(error.error) : { ok: true };
}

export function ClientPage() {
  const client = useRouteLoaderData<typeof clientLoader>("client")!; // the parent route loads it for this page
  const isAdmin = useRouteLoaderData<typeof appLoader>("app")?.user.agencyRole === "agency_admin";
  return (
    <div className="flex w-full flex-col gap-6">
      <Link to="/clients" className="flex items-center gap-1.5 self-start text-sm font-medium text-muted-foreground hover:text-foreground md:hidden max-md:min-h-11">
        <ChevronLeftIcon className="size-4" aria-hidden="true" />
        Client
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex min-w-0 items-center gap-4">
          <Monogram id={client.id} name={client.name} className="size-16 rounded-[0.875rem] text-[1.375rem]" />
          <div className="flex min-w-0 flex-col gap-1.5">
            <h1 className="text-title break-words">{client.name}</h1>
            <p className="text-muted-foreground">
              {isAdmin ? "Semua Brand milik Client ini." : "Brand milik Client ini yang ditugaskan kepada Anda."}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <NameDialog
            title="Ubah nama Client"
            description="Nama baru tampil di semua halaman. Brand dan aksesnya tidak berubah."
            label="Nama Client"
            submitLabel="Simpan nama"
            savedMessage="Nama Client diubah."
            hidden={{ intent: "rename" }}
            defaultName={client.name}
            trigger={
              <Button variant="outline" className="max-md:h-11">
                <PencilIcon data-icon="inline-start" />
                Ubah nama
              </Button>
            }
          />
          <NameDialog
            title="Tambah Brand"
            description={`Brand baru dibuat di bawah ${client.name}.`}
            label="Nama Brand"
            submitLabel="Simpan Brand"
            savedMessage="Brand tersimpan."
            hidden={{ intent: "brand" }}
            trigger={
              <Button className="max-md:h-11">
                <PlusIcon data-icon="inline-start" />
                Tambah Brand
              </Button>
            }
          />
        </div>
      </div>
      <h2 className="-mb-2 text-section">Brand</h2>
      {client.brands.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>Belum ada Brand</EmptyTitle>
            <EmptyDescription>
              {isAdmin
                ? "Brand yang ditambahkan ke Client ini akan tampil di sini."
                : "Brand yang Anda buat di Client ini akan tampil di sini. Anda langsung bisa bekerja di Brand tersebut."}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-4">
          {client.brands.map((b) => (
            <li key={b.id} className="flex flex-col overflow-hidden rounded-container border bg-card shadow-lift transition-colors hover:border-border-strong">
              <Link to={`/clients/${client.id}/brands/${b.id}`} className="flex flex-1 flex-col focus-visible:outline-offset-[-2px]">
                <div className="flex h-28 items-center justify-center border-b bg-muted">
                  <Monogram id={b.id} name={b.name} className="size-16 rounded-[1rem] text-xl" />
                </div>
                <span className="flex items-center justify-between gap-2 p-4 text-section break-words">
                  {b.name}
                  <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
