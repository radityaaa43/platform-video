import { isRouteErrorResponse, Link, useRevalidator, useRouteError } from "react-router";

import { Button } from "@/design-system/ui/button";
import { AuthShell } from "@/design-system/components/auth-shell";

function useErrorCopy() {
  const error = useRouteError();
  const status = isRouteErrorResponse(error) ? error.status : 0;
  if (status === 404 || status === 403) {
    return { retry: false, title: "Halaman tidak ditemukan", description: "Alamat ini tidak ada atau Anda tidak punya akses." };
  }
  if (status >= 500) {
    return { retry: true, title: "Halaman gagal dimuat", description: "Server tidak bisa memuat halaman ini. Coba lagi sebentar lagi." };
  }
  return { retry: true, title: "Halaman gagal dimuat", description: "Periksa koneksi Anda, lalu muat ulang halaman." };
}

/** Full-page error for routes outside the signed-in layout. */
export function RouteError() {
  const { retry, title, description } = useErrorCopy();
  return (
    <AuthShell title={title} description={description}>
      {retry ? <Button onClick={() => window.location.reload()}>Muat ulang</Button> : null}
      <Link to="/clients" className="text-sm font-semibold text-primary underline-offset-4 hover:underline max-md:flex max-md:min-h-11 max-md:items-center">
        Kembali ke daftar Client
      </Link>
    </AuthShell>
  );
}

/** Error inside the signed-in layout, so the navigation and Keluar stay available. */
export function PageError() {
  const { retry, title, description } = useErrorCopy();
  const revalidator = useRevalidator();
  return (
    <>
      <div className="flex flex-col gap-1.5">
        <h1 className="text-title">{title}</h1>
        <p className="max-w-[70ch] text-muted-foreground">{description}</p>
      </div>
      {retry ? (
        <Button className="self-start max-md:h-11" disabled={revalidator.state === "loading"} onClick={() => revalidator.revalidate()}>
          Muat ulang
        </Button>
      ) : (
        <Link to="/clients" className="self-start text-sm font-semibold text-primary underline-offset-4 hover:underline max-md:flex max-md:min-h-11 max-md:items-center">
          Kembali ke daftar Client
        </Link>
      )}
    </>
  );
}
