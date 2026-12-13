import { redirect, useLoaderData } from "react-router";

import { api } from "@/api/client";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";

export async function clientsLoader() {
  const { data, response } = await api.GET("/clients");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data.clients;
}

export function ClientsPage() {
  const clients = useLoaderData<typeof clientsLoader>();
  return (
    <>
      <h1 className="text-title font-semibold">Client</h1>
      {clients.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Belum ada Client</EmptyTitle>
            <EmptyDescription>Client yang Anda tambahkan akan tampil di sini.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y rounded-container border bg-card">
          {clients.map((c) => (
            <li key={c.id} className="px-4 py-3">
              {c.name}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
