import { UserXIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { redirect, useFetcher, useLoaderData, useRouteLoaderData, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { errorMessage, roleLabel } from "@/messages";
import type { appLoader } from "@/routes/app-layout";

export async function usersLoader() {
  const { data, response } = await api.GET("/users");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data.users;
}

type DisableResult = { ok: true } | { error: string };

export async function usersAction({ request }: ActionFunctionArgs): Promise<DisableResult> {
  const form = await request.formData();
  const { error, response } = await api.POST("/users/{userId}/disable", { params: { path: { userId: Number(form.get("userId")) } } });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}

export function UsersPage() {
  const users = useLoaderData<typeof usersLoader>();
  const me = useRouteLoaderData<typeof appLoader>("app")?.user;
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Pengguna" description="Semua akun di Studio. Menonaktifkan akun mengakhiri semua sesinya seketika." />
      {users.length === 0 ? (
        <EmptyState title="Belum ada pengguna" description="Akun yang dibuat lewat undangan akan tampil di sini." />
      ) : (
        <DataList>
          {users.map((u) => (
            <DataListRow
              key={u.id}
              title={<span className="break-all">{u.email}</span>}
              trailing={
                <>
                  {u.agencyRole ? <Badge variant="outline">{roleLabel[u.agencyRole]}</Badge> : null}
                  {u.disabled ? <Badge variant="destructive">Dinonaktifkan</Badge> : null}
                  {u.email === me?.email ? <Badge variant="secondary">Anda</Badge> : null}
                  {!u.disabled && u.email !== me?.email ? <DisableDialog id={u.id} email={u.email} /> : null}
                </>
              }
            />
          ))}
        </DataList>
      )}
    </div>
  );
}

function DisableDialog({ id, email }: { id: number; email: string }) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button variant="outline" size="sm" aria-label={`Nonaktifkan ${email}`} className="max-md:h-11">
            <UserXIcon data-icon="inline-start" />
            Nonaktifkan
          </Button>
        }
      />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Nonaktifkan {email}?</DialogTitle>
          <DialogDescription>
            Semua sesi akun ini berakhir seketika, dan akun tidak bisa masuk lagi. Peran di Brand tetap tercatat.
          </DialogDescription>
        </DialogHeader>
        {/* Mounted only while open, so each opening starts with a fresh request state. */}
        <DisableForm id={id} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

function DisableForm({ id, onDone }: { id: number; onDone: () => void }) {
  const fetcher = useFetcher<DisableResult>();
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" className="flex flex-col gap-4">
      <input type="hidden" name="userId" value={id} />
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <DialogFooter>
        <DialogClose render={<Button type="button" variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" variant="destructive" loading={fetcher.state !== "idle"} className="max-md:h-11">
          Nonaktifkan akun
        </Button>
      </DialogFooter>
    </fetcher.Form>
  );
}
