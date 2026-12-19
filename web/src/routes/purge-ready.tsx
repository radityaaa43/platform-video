import { redirect, useLoaderData } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from "@/design-system/ui/table";
import { PurgeBrand, PurgeVideoVersion } from "@/routes/purge";

type Ready = components["schemas"]["PurgeReady"];

/** What is due for a Purge: Brands by Retention Policy and Video Versions by Purge Deadline. Agency Admin only (the API answers 403 to anyone else). */
export async function purgeReadyLoader(): Promise<Ready> {
  const { data, response } = await api.GET("/purge-ready");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

const day = new Intl.DateTimeFormat("id-ID", { dateStyle: "long", timeZone: "UTC" });
const moment = new Intl.DateTimeFormat("id-ID", { dateStyle: "long", timeStyle: "short" });

export function PurgeReadyPage() {
  const { brands, videoVersions } = useLoaderData<typeof purgeReadyLoader>();
  return (
    <div className="flex w-full flex-col gap-8">
      <PageHeader
        title="Siap di-Purge"
        description="Media yang sudah waktunya dihapus: Brand yang masa retensi Client-nya berakhir, dan Video Version yang mendekati atau melewati Purge Deadline."
      />
      {brands.length === 0 && videoVersions.length === 0 ? (
        <EmptyState title="Belum ada yang siap di-Purge" description="Brand dan Video Version yang waktunya tiba akan muncul di sini." />
      ) : null}
      {videoVersions.length > 0 ? (
        <Section title="Video Version mendekati Purge Deadline">
          <Table>
            <TableCaption className="sr-only">Video Version yang siap di-Purge</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead>Video Version</TableHead>
                <TableHead className="text-right">Aksi</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {videoVersions.map((v) => (
                <TableRow key={v.videoVersionId}>
                  <TableCell className="align-top whitespace-normal">
                    <div className="flex flex-col gap-1">
                      <span className="font-medium">{`Video Version ${v.version}`}</span>
                      <span className="text-meta text-muted-foreground">{`${v.clientName} / ${v.brandName}`}</span>
                      <div className="flex flex-col items-start gap-1 text-meta">
                        <StatusBadge tone={v.reason === "overdue" ? "fail" : "waiting"}>{v.reason === "overdue" ? "Lewat batas" : "Mendekati batas"}</StatusBadge>
                        <span className="text-muted-foreground">{`Purge Deadline ${moment.format(new Date(v.purgeDeadline))}`}</span>
                      </div>
                    </div>
                  </TableCell>
                  <TableCell className="text-right align-top">
                    <PurgeVideoVersion brandId={v.brandId} videoVersionId={v.videoVersionId} ariaLabel={`Purge Video Version ${v.version} ${v.brandName}`} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Section>
      ) : null}
      {brands.length > 0 ? (
        <Section title="Brand yang masa retensinya berakhir">
          <Table>
            <TableCaption className="sr-only">Brand yang siap di-Purge</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead>Brand</TableHead>
                <TableHead className="text-right">Aksi</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {brands.map((b) => (
                <TableRow key={b.brandId}>
                  <TableCell className="align-top whitespace-normal">
                    <div className="flex flex-col gap-1">
                      <span className="font-medium">{b.brandName}</span>
                      <span className="text-meta text-muted-foreground">{b.clientName}</span>
                      <span className="text-meta text-muted-foreground">{`Masa retensi berakhir ${day.format(new Date(b.dueDate))}`}</span>
                    </div>
                  </TableCell>
                  <TableCell className="text-right align-top">
                    <PurgeBrand brandId={b.brandId} ariaLabel={`Purge Brand ${b.brandName}`} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Section>
      ) : null}
    </div>
  );
}
