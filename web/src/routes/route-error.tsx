import { isRouteErrorResponse, Link, useRouteError } from "react-router";

import { AuthShell } from "@/routes/login";

export function RouteError() {
  const error = useRouteError();
  const notFound = isRouteErrorResponse(error) && error.status === 404;
  return (
    <AuthShell
      title={notFound ? "Halaman tidak ditemukan" : "Halaman gagal dimuat"}
      description={notFound ? "Alamat ini tidak ada atau Anda tidak punya akses." : "Coba muat ulang halaman beberapa saat lagi."}
    >
      <Link to="/clients" className="text-sm font-medium text-primary underline underline-offset-4">
        Kembali ke daftar Client
      </Link>
    </AuthShell>
  );
}
