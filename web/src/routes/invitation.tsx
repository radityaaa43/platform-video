import { Form, Link, redirect, useFetcher, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api, setCsrfToken } from "@/api/client";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button, buttonVariants } from "@/components/ui/button";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import { brandRoleLabel, errorMessage, roleLabel } from "@/messages";
import { AuthShell } from "@/routes/login";

// The token travels in the URL fragment, which browsers never send to a server.
const tokenFromHash = () => window.location.hash.slice(1);

export async function invitationLoader({ request }: LoaderFunctionArgs) {
  // After signing in, the navigation to this page has not updated window.location yet, so read the request.
  const token = new URL(request.url).hash.slice(1) || tokenFromHash();
  const { data, error, response } = await api.POST("/invitations/lookup", { body: { token } });
  if (!data) {
    // 404 and 409 describe the Invitation; anything else is a failure to check it, so it can be retried.
    if (response.status !== 404 && response.status !== 409) throw new Response(null, { status: response.status });
    return { invitation: null, error: errorMessage(error?.error), signedInAs: null };
  }
  // An account that already exists claims the Invitation while signed in, so the page needs to know who is.
  let signedInAs: string | null = null;
  if (data.accountExists) {
    const session = await api.GET("/session");
    if (session.data) {
      setCsrfToken(session.data.csrfToken);
      signedInAs = session.data.user.email;
    } else if (session.response.status !== 401) {
      throw new Response(null, { status: session.response.status });
    }
  }
  return { invitation: data, error: null, signedInAs };
}

export async function invitationAction({ request }: ActionFunctionArgs) {
  const form = await request.formData();
  if (form.get("intent") === "claim") {
    const { error } = await api.POST("/invitations/claim", { body: { token: tokenFromHash() } });
    // The loader runs again after this and finds the Invitation used, so the page keeps what it granted from the form.
    return error ? { error: errorMessage(error.error) } : { claimed: String(form.get("grant") ?? "") };
  }
  const password = String(form.get("password") ?? "");
  // Count code points, as the server does, so an emoji counts as one character.
  if ([...password].length < 12) return { field: "password", message: "Kata sandi minimal 12 karakter." } as const;
  if (password !== form.get("confirm")) {
    return { field: "confirm", message: "Kedua kata sandi belum sama. Ketik ulang kata sandi yang sama." } as const;
  }
  const { error } = await api.POST("/invitations/accept", { body: { token: tokenFromHash(), password } });
  if (error) return { error: errorMessage(error.error) };
  return redirect("/login?accepted=1");
}

export function InvitationPage() {
  const { invitation, error, signedInAs } = useLoaderData<typeof invitationLoader>();
  // A fetcher posts without navigating, so the #token stays in the URL for a second attempt.
  const fetcher = useFetcher<typeof invitationAction>();
  const result = fetcher.data;
  const submitting = fetcher.state !== "idle";

  if (result && "claimed" in result) {
    return (
      <AuthShell title="Undangan diterima" description={`Anda sekarang punya ${result.claimed}.`}>
        <Link to="/clients" className="text-sm font-medium text-primary underline underline-offset-4">
          Buka Studio
        </Link>
      </AuthShell>
    );
  }

  if (!invitation) {
    return (
      <AuthShell title="Undangan tidak bisa dipakai">
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
        <Link to="/login" className="text-sm font-semibold text-primary underline-offset-4 hover:underline max-md:flex max-md:min-h-11 max-md:items-center">
          Ke halaman masuk
        </Link>
      </AuthShell>
    );
  }
  const target = invitation.brandName ? ` di ${invitation.brandName}` : "";
  if (invitation.accountExists) {
    return (
      <AuthShell title="Terima undangan" description={`Undangan untuk ${invitation.email} sebagai ${roleName(invitation)}${target}.`}>
        {result && "error" in result ? (
          <Alert variant="destructive" role="alert">
            <AlertDescription>{result.error}</AlertDescription>
          </Alert>
        ) : null}
        {signedInAs === invitation.email ? (
          <fetcher.Form method="post" className="flex flex-col gap-6">
            <input type="hidden" name="intent" value="claim" />
            <input type="hidden" name="grant" value={`peran ${roleName(invitation)}${target}`} />
            <Button type="submit" disabled={submitting} className="max-md:h-11">
              {submitting ? <Spinner data-icon="inline-start" /> : null}
              Terima undangan
            </Button>
          </fetcher.Form>
        ) : signedInAs ? (
          <>
            <Alert role="alert">
              <AlertDescription>Anda masuk sebagai {signedInAs}, tetapi undangan ini untuk {invitation.email}. Keluar, lalu buka lagi tautan undangan.</AlertDescription>
            </Alert>
            <Form method="post" action="/logout">
              <Button type="submit" variant="outline" className="w-full max-md:h-11">
                Keluar
              </Button>
            </Form>
          </>
        ) : (
          <>
            <Alert role="status">
              <AlertDescription>Email ini sudah punya akun. Masuk dengan akun tersebut, lalu terima undangan.</AlertDescription>
            </Alert>
            <Link
              to={`/login?next=${encodeURIComponent(`/invitation#${tokenFromHash()}`)}`}
              className={buttonVariants({ className: "max-md:h-11" })}
            >
              Masuk untuk menerima
            </Link>
          </>
        )}
      </AuthShell>
    );
  }
  const invalid = result && "field" in result ? result : undefined;
  const fieldProps = (name: "password" | "confirm") =>
    invalid?.field === name ? { "aria-invalid": true, "aria-describedby": `${name}-error` } : { "aria-describedby": name === "password" ? "password-help" : undefined };
  return (
    <AuthShell title="Terima undangan" description={`Undangan untuk ${invitation.email} sebagai ${roleName(invitation)}${target}. Buat kata sandi untuk akun ini.`}>
      {result && "error" in result ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{result.error}</AlertDescription>
        </Alert>
      ) : null}
      <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
        {/* Lets a password manager save the new password under the right account. */}
        <input type="email" name="username" autoComplete="username" value={invitation.email} readOnly hidden />
        <FieldGroup>
          <Field data-invalid={invalid?.field === "password" || undefined}>
            <FieldLabel htmlFor="password">Kata sandi baru</FieldLabel>
            <Input id="password" name="password" type="password" autoComplete="new-password" maxLength={128} className="max-md:h-11" {...fieldProps("password")} />
            {invalid?.field === "password" ? (
              <FieldError id="password-error">{invalid.message}</FieldError>
            ) : (
              <FieldDescription id="password-help">Minimal 12 karakter.</FieldDescription>
            )}
          </Field>
          <Field data-invalid={invalid?.field === "confirm" || undefined}>
            <FieldLabel htmlFor="confirm">Ulangi kata sandi</FieldLabel>
            <Input id="confirm" name="confirm" type="password" autoComplete="new-password" className="max-md:h-11" {...fieldProps("confirm")} />
            {invalid?.field === "confirm" ? <FieldError id="confirm-error">{invalid.message}</FieldError> : null}
          </Field>
        </FieldGroup>
        <Button type="submit" disabled={submitting} className="max-md:h-11">
          {submitting ? <Spinner data-icon="inline-start" /> : null}
          Simpan kata sandi
        </Button>
      </fetcher.Form>
    </AuthShell>
  );
}

/** The role the Invitation grants: a Brand role, or the Agency-level role of the bootstrap Invitation. */
function roleName(invitation: { role: string; agencyRole: string }) {
  return brandRoleLabel[invitation.role] ?? roleLabel[invitation.agencyRole] ?? invitation.role;
}
