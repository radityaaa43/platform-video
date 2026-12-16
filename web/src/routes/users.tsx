import { EllipsisIcon, UserXIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { redirect, useFetcher, useLoaderData, useRouteLoaderData, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/design-system/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/design-system/ui/dropdown-menu";
import { Input } from "@/design-system/ui/input";
import { brandRoleLabel, errorMessage, roleLabel } from "@/messages";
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

type User = Awaited<ReturnType<typeof usersLoader>>[number];

/** "Kopi Pagi: Editor, QC Reviewer" per Brand, in the order the API gives. */
function brandRoleSummary(u: User): string[] {
  const byBrand = new Map<number, { name: string; roles: string[] }>();
  for (const r of u.brandRoles) {
    const entry = byBrand.get(r.brandId) ?? { name: r.brandName, roles: [] };
    entry.roles.push(brandRoleLabel[r.role] ?? r.role);
    byBrand.set(r.brandId, entry);
  }
  return [...byBrand.values()].map((b) => `${b.name}: ${b.roles.join(", ")}`);
}

function matches(u: User, query: string): boolean {
  const haystack = [u.email, (u.agencyRole && roleLabel[u.agencyRole]) || "", ...brandRoleSummary(u)].join(" ").toLowerCase();
  return query
    .toLowerCase()
    .split(/\s+/)
    .every((word) => haystack.includes(word));
}

export function UsersPage() {
  const users = useLoaderData<typeof usersLoader>();
  const me = useRouteLoaderData<typeof appLoader>("app")?.user;
  const [query, setQuery] = useState("");
  // The menu opens one shared dialog; `target` stays set while it closes so its title does not blank out.
  const [target, setTarget] = useState<User | null>(null);
  const [open, setOpen] = useState(false);
  const shown = users.filter((u) => matches(u, query.trim()));
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader title="Pengguna" description="Semua akun di Studio. Menonaktifkan akun mengakhiri semua sesinya seketika." />
      {users.length === 0 ? (
        <EmptyState title="Belum ada pengguna" description="Akun yang dibuat lewat undangan akan tampil di sini." />
      ) : (
        <>
          <Input type="search" aria-label="Cari pengguna" placeholder="Cari email, peran, atau Brand" value={query} onChange={(e) => setQuery(e.target.value)} className="max-w-md max-md:h-11" />
          {shown.length === 0 ? (
            <EmptyState title="Tidak ada pengguna yang cocok" description="Ubah kata kunci pencarian Anda." />
          ) : (
            <DataList>
              {shown.map((u) => (
                <DataListRow
                  key={u.id}
                  title={<span className="break-all">{u.email}</span>}
                  meta={brandRoleSummary(u).join(" · ") || "Belum punya peran Brand"}
                  trailing={
                    <>
                      {u.agencyRole ? <Badge variant="outline">{roleLabel[u.agencyRole]}</Badge> : null}
                      {u.disabled ? <Badge variant="destructive">Dinonaktifkan</Badge> : null}
                      {u.email === me?.email ? <Badge variant="secondary">Anda</Badge> : null}
                      {!u.disabled && u.email !== me?.email ? (
                        <DropdownMenu>
                          <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label={`Aksi untuk ${u.email}`} className="max-md:size-11" />}>
                            <EllipsisIcon />
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end" className="min-w-44">
                            <DropdownMenuItem
                              variant="destructive"
                              onClick={() => {
                                setTarget(u);
                                setOpen(true);
                              }}
                            >
                              <UserXIcon />
                              Nonaktifkan
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      ) : null}
                    </>
                  }
                />
              ))}
            </DataList>
          )}
        </>
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Nonaktifkan {target?.email}?</DialogTitle>
            <DialogDescription>
              Semua sesi akun ini berakhir seketika, dan akun tidak bisa masuk lagi. Peran di Brand tetap tercatat.
            </DialogDescription>
          </DialogHeader>
          {/* Mounted only while open, so each opening starts with a fresh request state. */}
          {target ? <DisableForm id={target.id} onDone={() => setOpen(false)} /> : null}
        </DialogContent>
      </Dialog>
    </div>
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
