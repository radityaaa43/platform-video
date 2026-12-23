import { redirect, useLoaderData, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { approvalLabel, approvalTone } from "@/routes/approval-form";
import { UnselectedNotice, useUnselected } from "@/routes/mandate-selection";
import { channelLabel, type PublicationPackage } from "@/routes/publication-form";

export async function approvalsLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [{ data, response }, mandate] = await Promise.all([api.GET("/brands/{brandId}/publication-packages", { params: { path } }), api.GET("/brands/{brandId}/mandate", { params: { path } })]);
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return { brand: data.brand, packages: data.packages.filter((p) => p.approval), mandate: mandate.data };
}

const row = (brandId: number, p: PublicationPackage) => {
  const approval = p.approval!;
  return (
    <DataListRow
      key={p.id}
      to={`/brands/${brandId}/approvals/${p.id}`}
      title={p.variant.coreMessage}
      meta={
        <span className="flex flex-col items-start gap-1.5">
          {`${p.variant.campaignName}, Variant ${p.variant.position}, ${channelLabel[p.account.channel]} @${p.account.handle}, versi ${p.version}`}
          <StatusBadge tone={approvalTone[approval.state]}>{approvalLabel[approval.state]}</StatusBadge>
        </span>
      }
    />
  );
};

/** The Brand Approver's portal: the packages waiting for their decision first, then every other submitted package. Phone first. */
export function ApprovalsPage() {
  const { brand, packages, mandate } = useLoaderData<typeof approvalsLoader>();
  const unselected = useUnselected(brand.id, "brand_approver", mandate);
  const decisionsNeeded = mandate?.version.approvalAndQcRequired || packages.some((p) => p.approval!.state === "pending");
  const mine = packages.filter((p) => p.approval!.canDecide && p.approval!.state === "pending");
  const rest = packages.filter((p) => !mine.includes(p));
  return (
    <div className="flex w-full flex-col gap-8">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Persetujuan"
        description="Periksa video, script, Approved Claim, dan caption setiap Publication Package, lalu setujui atau minta revisi."
      />
      <Section title="Menunggu keputusan Anda">
        {unselected && mandate && decisionsNeeded ? (
          <UnselectedNotice role="brand_approver" accountManagers={mandate.accountManagers} />
        ) : mine.length === 0 ? (
          <EmptyState title="Tidak ada package yang menunggu Anda" description="Package yang diajukan Editor dan perlu keputusan Anda muncul di sini." />
        ) : (
          <DataList>{mine.map((p) => row(brand.id, p))}</DataList>
        )}
      </Section>
      {rest.length > 0 ? (
        <Section title="Package lainnya">
          <DataList>{rest.map((p) => row(brand.id, p))}</DataList>
        </Section>
      ) : null}
    </div>
  );
}
