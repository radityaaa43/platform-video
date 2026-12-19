import { PencilIcon, PlusIcon } from "lucide-react";
import { redirect, useRouteLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { CostLabel, hasCost } from "@/design-system/components/cost-label";
import { EmptyState } from "@/design-system/components/empty-state";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { Monogram, monogramTiles } from "@/design-system/components/monogram";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { toast } from "@/design-system/ui/sonner";
import type { appLoader } from "@/routes/app-layout";
import { invalidNameResult, nameFailure, NameDialog, readName, type NameResult } from "@/routes/name-dialog";
import { RetentionPolicy } from "@/routes/retention-policy";
import { saveRetentionPolicy, type RetentionPolicyResult } from "@/routes/retention-policy-form";

export async function clientLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/clients/{clientId}", { params: { path: { clientId: Number(params.clientId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The form's `intent` says which request this is: save the Retention Policy, rename the Client or add a Brand to it. A saved Brand opens on its access page. */
export async function clientAction({ params, request }: ActionFunctionArgs): Promise<NameResult | RetentionPolicyResult | Response> {
  const form = await request.formData();
  if (form.get("intent") === "retention") return saveRetentionPolicy(Number(params.clientId), form);
  const name = readName(form);
  if (!name) return invalidNameResult;
  const path = { clientId: Number(params.clientId) };
  if (form.get("intent") === "rename") {
    const { error, response } = await api.PATCH("/clients/{clientId}", { params: { path }, body: { name } });
    if (response.status === 401) throw redirect("/login");
    return error ? nameFailure(error.error) : { ok: true };
  }
  const { data, error, response } = await api.POST("/clients/{clientId}/brands", { params: { path }, body: { name } });
  if (response.status === 401) throw redirect("/login");
  if (!data) return nameFailure(error?.error);
  toast("Brand tersimpan.");
  return redirect(`/clients/${path.clientId}/brands/${data.id}`);
}

export function ClientPage() {
  const client = useRouteLoaderData<typeof clientLoader>("client")!; // the parent route loads it for this page
  const isAdmin = useRouteLoaderData<typeof appLoader>("app")?.user.agencyRole === "agency_admin";
  // With no Brand yet the empty state carries this button, so the page never shows two.
  const addBrand = (
    <NameDialog
      title="Tambah Brand"
      description={`Brand baru dibuat di bawah ${client.name}.`}
      label="Nama Brand"
      submitLabel="Simpan Brand"
      hidden={{ intent: "brand" }}
      trigger={
        <Button className="max-md:h-11">
          <PlusIcon data-icon="inline-start" />
          Tambah Brand
        </Button>
      }
    />
  );
  const tiles = monogramTiles(client.brands);
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: "/clients", label: "Client" }}
        leading={<Monogram id={client.id} name={client.name} className="size-16 rounded-[0.875rem] text-[1.375rem]" />}
        title={client.name}
        description={
          <>
            {isAdmin ? "Semua Brand milik Client ini." : "Brand milik Client ini yang ditugaskan kepada Anda."}
            {hasCost(client.cost) ? (
              <>
                {" "}
                <CostLabel totals={client.cost} label="Total biaya" />.
              </>
            ) : null}
          </>
        }
        actions={
          <>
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
            {client.brands.length > 0 ? addBrand : null}
          </>
        }
      />
      <Section title="Brand">
        {client.brands.length === 0 ? (
          <EmptyState
            title="Belum ada Brand"
            action={addBrand}
            description={
              isAdmin
                ? "Brand yang ditambahkan ke Client ini akan tampil di sini."
                : "Brand yang Anda buat di Client ini akan tampil di sini. Anda langsung bisa bekerja di Brand tersebut."
            }
          />
        ) : (
          <DataList>
            {client.brands.map((b) => (
              <DataListRow
                key={b.id}
                to={`/clients/${client.id}/brands/${b.id}`}
                leading={<Monogram id={b.id} name={b.name} tile={tiles.get(b.id)} />}
                title={b.name}
                meta={
                  <>
                    {`${b.campaignCount} Campaign`}
                    {hasCost(b.cost) ? (
                      <>
                        {" · "}
                        <CostLabel totals={b.cost} />
                      </>
                    ) : null}
                  </>
                }
                trailing={b.approvalCount > 0 ? <StatusBadge tone="waiting">{`${b.approvalCount} menunggu persetujuan`}</StatusBadge> : undefined}
              />
            ))}
          </DataList>
        )}
      </Section>
      <RetentionPolicy policy={client} canEdit={isAdmin} />
    </div>
  );
}
