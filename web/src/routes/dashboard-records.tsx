import { redirect, useLoaderData, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { dashboardQuery, dashboardSearch } from "@/lib/dashboard-filter";
import { channelLabel } from "@/routes/publication-form";

const when = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium" });

/** The Variant page of a record (the Storyboard route keeps the Variant in ?variant=). */
const variantPage = (r: { brandId: number; campaignId: number; adId: number; variantId: number }) =>
  `/brands/${r.brandId}/campaigns/${r.campaignId}/storyboards/${r.adId}?variant=${r.variantId}`;

/** What opens behind a Dashboard total: the same filters, so the list holds exactly the records the total counts. */
async function signedIn(request: Request) {
  const { response } = await api.GET("/session");
  if (response.status === 401) throw redirect("/login");
  return dashboardQuery(new URL(request.url).searchParams);
}

export async function deliverablesLoader({ request }: LoaderFunctionArgs) {
  const query = await signedIn(request);
  const { data, response } = await api.GET("/dashboard/deliverables", { params: { query } });
  if (!data) throw new Response(null, { status: response.status });
  return { ...data, search: dashboardSearch(query) };
}

export async function postsLoader({ request }: LoaderFunctionArgs) {
  const query = await signedIn(request);
  const { data, response } = await api.GET("/dashboard/posts", { params: { query } });
  if (!data) throw new Response(null, { status: response.status });
  return { ...data, search: dashboardSearch(query) };
}

export function DeliverablesPage() {
  const { deliverables, search } = useLoaderData<typeof deliverablesLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        title="Deliverable disetujui"
        description={`${deliverables.length} Variant dengan paket publikasi yang disetujui, masing-masing dihitung sekali. Daftar ini mengikuti filter Dashboard.`}
        back={{ to: `/dashboard${search}`, label: "Dashboard" }}
      />
      {deliverables.length ? (
        <DataList>
          {deliverables.map((d) => (
            <DataListRow key={d.variantId} to={variantPage(d)} title={`Variant ${d.variantPosition}: ${d.coreMessage}`} meta={`${d.brandName}, ${d.campaignName}`} />
          ))}
        </DataList>
      ) : (
        <EmptyState title="Belum ada Deliverable disetujui" description="Tidak ada Variant yang cocok dengan filter ini. Ubah filter di Dashboard." />
      )}
    </div>
  );
}

export function PostsPage() {
  const { posts, search } = useLoaderData<typeof postsLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        title="Post terbit"
        description={`${posts.length} Post yang sudah terbit, dihitung terpisah dari Deliverable. Daftar ini mengikuti filter Dashboard.`}
        back={{ to: `/dashboard${search}`, label: "Dashboard" }}
      />
      {posts.length ? (
        <DataList>
          {posts.map((p) => (
            <DataListRow
              key={p.intentId}
              to={variantPage(p)}
              title={`${channelLabel[p.channel]} @${p.handle}`}
              meta={`${p.brandName}, ${p.campaignName}, Variant ${p.variantPosition}, terbit ${when.format(new Date(p.publishedAt))}`}
            />
          ))}
        </DataList>
      ) : (
        <EmptyState title="Belum ada Post terbit" description="Tidak ada Post yang cocok dengan filter ini. Ubah filter di Dashboard." />
      )}
    </div>
  );
}
