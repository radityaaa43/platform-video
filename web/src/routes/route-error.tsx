import { isRouteErrorResponse, Link, useParams, useRevalidator, useRouteError, useRouteLoaderData } from "react-router";

import { Button } from "@/design-system/ui/button";
import { AuthShell } from "@/design-system/components/auth-shell";
import { retryChunks } from "@/lib/page-loads";
import type { appLoader } from "@/routes/app-layout";
import { UnassignedBrand } from "@/routes/unassigned-brand";

const linkClass = "text-sm font-semibold text-primary underline-offset-4 hover:underline max-md:flex max-md:min-h-11 max-md:items-center";

function useErrorCopy() {
  const error = useRouteError();
  const status = isRouteErrorResponse(error) ? error.status : 0;
  if (status === 404 || status === 403) {
    return { status, retry: false, title: "Halaman tidak ditemukan", description: "Alamat ini tidak ada atau Anda tidak punya akses." };
  }
  if (status >= 500) {
    return { status, retry: true, title: "Halaman gagal dimuat", description: "Server tidak bisa memuat halaman ini. Coba lagi sebentar lagi." };
  }
  return { status, retry: true, title: "Halaman gagal dimuat", description: "Periksa koneksi Anda, lalu coba lagi." };
}

/** Where a way back leads: the Clients for Agency staff, who work from them; the person's own Brands for everyone else. */
function useWayBack() {
  const session = useRouteLoaderData<typeof appLoader>("app");
  return session?.user.agencyRole ? { to: "/clients", label: "Kembali ke daftar Client" } : { to: "/brands", label: "Kembali ke Brand saya" };
}

/** Full-page error for routes outside the signed-in layout. */
export function RouteError() {
  const { retry, title, description } = useErrorCopy();
  const back = useWayBack();
  return (
    <AuthShell title={title} description={description}>
      {retry ? <Button onClick={() => window.location.reload()}>Coba lagi</Button> : null}
      <Link to={back.to} className={linkClass}>
        {back.label}
      </Link>
    </AuthShell>
  );
}

/** Error inside the signed-in layout, so the navigation and Keluar stay available. */
export function PageError() {
  const { status, retry, title, description } = useErrorCopy();
  const revalidator = useRevalidator();
  const retryLoad = () => {
    retryChunks();
    void revalidator.revalidate();
  };
  const back = useWayBack();
  const session = useRouteLoaderData<typeof appLoader>("app");
  const brandId = Number(useParams().brandId);
  const notFound = (
    <>
      <div className="flex flex-col gap-1.5">
        <h1 className="text-title">{title}</h1>
        <p className="max-w-[70ch] text-muted-foreground">{description}</p>
      </div>
      {retry ? (
        <Button className="self-start max-md:h-11" disabled={revalidator.state === "loading"} onClick={retryLoad}>
          Coba lagi
        </Button>
      ) : null}
      <Link to={back.to} className={`self-start ${linkClass}`}>
        {back.label}
      </Link>
    </>
  );
  // A Brand page answers 404 to an Agency Admin with no assignment there; if the Brand exists, say so and offer the assignment.
  if (status === 404 && session?.user.agencyRole === "agency_admin" && brandId > 0 && !session.brands.some((b) => b.id === brandId)) {
    return <UnassignedBrand brandId={brandId} email={session.user.email} fallback={notFound} />;
  }
  return notFound;
}
