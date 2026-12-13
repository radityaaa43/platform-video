import { isRouteErrorResponse, Link, useRevalidator, useRouteError } from "react-router";

import { Button } from "@/components/ui/button";
import { AuthShell } from "@/routes/login";

function useErrorCopy() {
  const error = useRouteError();
  const status = isRouteErrorResponse(error) ? error.status : 0;
  if (status === 404 || status === 403) {
    return { retry: false, title: "Halaman tidak ditemukan", description: "Alamat ini tidak ada atau Anda tidak punya akses." };
  }
  return { retry: true, title: "Halaman gagal dimuat", description: "Periksa koneksi Anda, lalu muat ulang halaman." };
}

/** Full-page error for routes outside the signed-in layout. */
export function RouteError() {
  const { retry, title, description } = useErrorCopy();
  return (
    <AuthShell title={title} description={description}>
      {retry ? <Button onClick={() => window.location.reload()}>Muat ulang</Button> : null}
      <Link to="/clients" className="text-sm font-medium text-primary underline underline-offset-4">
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
      <h1 className="text-title font-semibold">{title}</h1>
      <p className="text-muted-foreground">{description}</p>
      {retry ? (
        <Button className="self-start max-md:h-11" disabled={revalidator.state === "loading"} onClick={() => revalidator.revalidate()}>
          Muat ulang
        </Button>
      ) : null}
    </>
  );
}
