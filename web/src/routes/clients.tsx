import { useLoaderData } from "react-router";

import { api } from "@/api/client";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";

export async function clientsLoader() {
  const { data, error } = await api.GET("/clients");
  if (error || !data) throw new Response(null, { status: 500 });
  return data.clients;
}

export function ClientsPage() {
  const clients = useLoaderData<typeof clientsLoader>();
  return (
    <>
      <h1 className="text-[1.625rem] leading-[2.125rem] font-semibold">Client</h1>
      {clients.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Belum ada Client</EmptyTitle>
            <EmptyDescription>Client yang ditambahkan ke Studio akan tampil di sini.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y rounded-[0.625rem] border bg-card">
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
