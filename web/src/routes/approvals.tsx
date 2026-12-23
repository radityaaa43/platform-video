import { redirect, useLoaderData, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { PublicationStatusBadge } from "@/design-system/components/publication-status-badge";
import { Section } from "@/design-system/components/section";
import { UnselectedNotice, useUnselected } from "@/routes/mandate-selection";
import { byVideo } from "@/routes/approval-form";
import { accountName, byAccount, reviewLink, type PublicationPackage } from "@/routes/publication-form";

export async function approvalsLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [{ data, response }, mandate] = await Promise.all([api.GET("/brands/{brandId}/publication-packages", { params: { path } }), api.GET("/brands/{brandId}/mandate", { params: { path } })]);
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return { brand: data.brand, packages: data.packages.filter((p) => p.approval), mandate: mandate.data };
}

const waitsForMe = (p: PublicationPackage) => p.approval!.canDecide && p.approval!.state === "pending";

/** One video, with where it stands per account. */
const row = (brandId: number, video: PublicationPackage[]) => {
  const first = video[0]!;
  return (
    <DataListRow
      key={first.videoVersionId}
      to={reviewLink(brandId, first)}
      title={first.variant.coreMessage}
      meta={
        <span className="flex flex-col items-start gap-1.5">
          {`${first.variant.campaignName}, Variant ${first.variant.position}`}
          {[...video].sort(byAccount).map((p) => (
            <span key={p.id} className="flex flex-wrap items-center gap-x-2 gap-y-1">
              {`${accountName(p)}, versi ${p.version}`}
              <PublicationStatusBadge status={p.publicationStatus} />
            </span>
          ))}
        </span>
      }
    />
  );
};

/** The Brand Approver's portal: the videos with a package waiting for their decision first, then every other video with a submitted package. Phone first. */
export function ApprovalsPage() {
  const { brand, packages, mandate } = useLoaderData<typeof approvalsLoader>();
  const unselected = useUnselected(brand.id, "brand_approver", mandate);
  const decisionsNeeded = mandate?.version.approvalAndQcRequired || packages.some((p) => p.approval!.state === "pending");
  const videos = byVideo(packages);
  const mine = videos.filter((v) => v.some(waitsForMe));
  const rest = videos.filter((v) => !mine.includes(v));
  return (
    <div className="flex w-full flex-col gap-8">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Persetujuan"
        description="Periksa setiap video dengan caption dan cover semua akunnya, lalu setujui atau minta revisi sekaligus."
      />
      <Section title="Menunggu keputusan Anda">
        {unselected && mandate && decisionsNeeded ? (
          <UnselectedNotice role="brand_approver" accountManagers={mandate.accountManagers} />
        ) : mine.length === 0 ? (
          <EmptyState title="Tidak ada paket posting yang menunggu Anda" description="Paket posting yang diajukan Editor dan perlu keputusan Anda muncul di sini." />
        ) : (
          <DataList>{mine.map((v) => row(brand.id, v))}</DataList>
        )}
      </Section>
      {rest.length > 0 ? (
        <Section title="Paket posting lainnya">
          <DataList>{rest.map((v) => row(brand.id, v))}</DataList>
        </Section>
      ) : null}
    </div>
  );
}
