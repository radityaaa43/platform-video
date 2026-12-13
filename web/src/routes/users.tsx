import { UserXIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { redirect, useFetcher, useLoaderData, useRouteLoaderData, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Spinner } from "@/components/ui/spinner";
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
    <div className="flex w-full max-w-5xl flex-col gap-6">
      <div className="flex flex-col gap-1">
        <h1 className="text-title font-semibold">Pengguna</h1>
        <p className="text-muted-foreground">Semua akun di Studio. Menonaktifkan akun mengakhiri semua sesinya seketika.</p>
      </div>
      {users.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Belum ada pengguna</EmptyTitle>
            <EmptyDescription>Akun yang dibuat lewat undangan akan tampil di sini.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="flex flex-col divide-y rounded-container border bg-card">
          {users.map((u) => (
            <li key={u.id} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 p-4">
              <span className="min-w-0 font-medium break-all">{u.email}</span>
              <div className="flex flex-wrap items-center gap-2">
                {u.agencyRole ? <Badge variant="outline">{roleLabel[u.agencyRole]}</Badge> : null}
                {u.disabled ? <Badge variant="destructive">Dinonaktifkan</Badge> : null}
                {u.email === me?.email ? <Badge variant="secondary">Anda</Badge> : null}
                {!u.disabled && u.email !== me?.email ? <DisableDialog id={u.id} email={u.email} /> : null}
              </div>
            </li>
          ))}
        </ul>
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
        <Button type="submit" variant="destructive" disabled={fetcher.state !== "idle"} className="max-md:h-11">
          {fetcher.state !== "idle" ? <Spinner data-icon="inline-start" /> : null}
          Nonaktifkan akun
        </Button>
      </DialogFooter>
    </fetcher.Form>
  );
}
