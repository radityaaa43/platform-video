import { redirect, useLoaderData, useSearchParams, Link, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Field, FieldLabel } from "@/components/ui/field";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { auditActionLabel } from "@/messages";

const number = (v: string | null) => (v ? Number(v) : undefined);

/** The URL holds the filters (brandId, actorId, action) and the page cursor (before), so a filtered view can be linked. */
export async function auditLoader({ request }: LoaderFunctionArgs) {
  const p = new URL(request.url).searchParams;
  const { data, response } = await api.GET("/audit-events", {
    params: { query: { brandId: number(p.get("brandId")), actorId: number(p.get("actorId")), action: p.get("action") ?? undefined, before: number(p.get("before")) } },
  });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

const when = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "medium" });

function FilterSelect({ id, label, param, items }: { id: string; label: string; param: string; items: { label: string; value: string | null }[] }) {
  const [params, setParams] = useSearchParams();
  return (
    <Field className="md:w-60">
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Select
        items={items}
        value={params.get(param)}
        onValueChange={(value) => {
          const next = new URLSearchParams(params);
          next.delete("before"); // a new filter starts again from the newest event
          if (value) next.set(param, value);
          else next.delete(param);
          setParams(next);
        }}
      >
        <SelectTrigger id={id} className="w-full max-md:h-11">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>
            {items.map((item) => (
              <SelectItem key={item.value ?? "all"} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
    </Field>
  );
}

export function AuditPage() {
  const page = useLoaderData<typeof auditLoader>();
  const [params] = useSearchParams();
  const filtered = ["brandId", "actorId", "action"].some((k) => params.has(k));
  const older = new URLSearchParams(params);
  if (page.nextBefore) older.set("before", String(page.nextBefore));
  return (
    <div className="flex w-full max-w-6xl flex-col gap-6">
      <div className="flex flex-col gap-1">
        <h1 className="text-title font-semibold">Jejak audit</h1>
        <p className="text-muted-foreground">
          Siapa mengubah akses dan membuka materi Client, dari yang terbaru. Percobaan akses yang ditolak ikut tercatat.
        </p>
      </div>
      <div className="flex flex-col items-stretch gap-3 md:flex-row md:items-end">
        <FilterSelect
          id="audit-brand"
          label="Brand"
          param="brandId"
          items={[{ label: "Semua Brand", value: null }, ...page.brands.map((b) => ({ label: `${b.clientName} / ${b.name}`, value: String(b.id) }))]}
        />
        <FilterSelect
          id="audit-person"
          label="Orang"
          param="actorId"
          items={[{ label: "Semua orang", value: null }, ...page.people.map((p) => ({ label: p.email, value: String(p.id) }))]}
        />
        <FilterSelect
          id="audit-action"
          label="Aksi"
          param="action"
          items={[{ label: "Semua aksi", value: null }, ...page.actions.map((a) => ({ label: auditActionLabel(a), value: a }))]}
        />
        {filtered ? (
          <Button variant="outline" className="max-md:h-11" render={<Link to="/audit" />}>
            Atur ulang
          </Button>
        ) : null}
      </div>
      {page.events.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>Tidak ada kejadian</EmptyTitle>
            <EmptyDescription>Tidak ada catatan yang cocok dengan filter ini. Ubah filter atau atur ulang.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <div className="rounded-container border bg-card">
          <Table>
            <TableCaption className="sr-only">Kejadian audit, dari yang terbaru</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead className="max-md:hidden">Waktu</TableHead>
                <TableHead>Aksi</TableHead>
                <TableHead className="max-md:hidden">Orang</TableHead>
                <TableHead className="max-md:hidden">Brand</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {page.events.map((e) => (
                <TableRow key={e.id}>
                  <TableCell className="align-top max-md:hidden">{when.format(new Date(e.createdAt))}</TableCell>
                  <TableCell className="align-top whitespace-normal">
                    <div className="flex flex-col gap-1">
                      <span className="text-xs text-muted-foreground md:hidden">{when.format(new Date(e.createdAt))}</span>
                      <Badge variant={e.action === "access.denied" ? "destructive" : "outline"} className="self-start">
                        {auditActionLabel(e.action)}
                      </Badge>
                      <span className="text-xs break-all text-muted-foreground">
                        {[`${e.subjectType}${e.subjectId ? ` #${e.subjectId}` : ""}`, ...Object.entries(e.metadata).map(([k, v]) => `${k}: ${v}`)].join(" · ")}
                      </span>
                      <span className="text-xs break-words md:hidden">
                        {e.actorEmail ?? "Sistem"}
                        {e.brandName ? ` · ${e.brandName}` : ""}
                      </span>
                    </div>
                  </TableCell>
                  <TableCell className="align-top break-all whitespace-normal max-md:hidden">{e.actorEmail ?? "Sistem"}</TableCell>
                  <TableCell className="align-top whitespace-normal max-md:hidden">{e.brandName ?? "-"}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      <div className="flex gap-2">
        {params.has("before") ? (
          <Button variant="outline" className="max-md:h-11" render={<Link to={`/audit?${new URLSearchParams([...params].filter(([k]) => k !== "before"))}`} />}>
            Kembali ke yang terbaru
          </Button>
        ) : null}
        {page.nextBefore ? (
          <Button variant="outline" className="max-md:h-11" render={<Link to={`/audit?${older}`} />}>
            Lebih lama
          </Button>
        ) : null}
      </div>
    </div>
  );
}
