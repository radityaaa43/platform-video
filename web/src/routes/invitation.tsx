import { Link, redirect, useFetcher, useLoaderData, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import { errorMessage, roleLabel } from "@/messages";
import { AuthShell } from "@/routes/login";

// The token travels in the URL fragment, which browsers never send to a server.
const tokenFromHash = () => window.location.hash.slice(1);

export async function invitationLoader() {
  const { data, error, response } = await api.POST("/invitations/lookup", { body: { token: tokenFromHash() } });
  if (data) return { invitation: data, error: null };
  // 404 and 409 describe the Invitation; anything else is a failure to check it, so it can be retried.
  if (response.status !== 404 && response.status !== 409) throw new Response(null, { status: response.status });
  return { invitation: null, error: errorMessage(error?.error) };
}

export async function invitationAction({ request }: ActionFunctionArgs) {
  const form = await request.formData();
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
  const { invitation, error } = useLoaderData<typeof invitationLoader>();
  // A fetcher posts without navigating, so the #token stays in the URL for a second attempt.
  const fetcher = useFetcher<typeof invitationAction>();
  const result = fetcher.data;
  const submitting = fetcher.state !== "idle";

  if (!invitation) {
    return (
      <AuthShell title="Undangan tidak bisa dipakai">
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
        <Link to="/login" className="text-sm font-medium text-primary underline underline-offset-4">
          Ke halaman masuk
        </Link>
      </AuthShell>
    );
  }
  const role = roleLabel[invitation.agencyRole] ?? invitation.agencyRole;
  const invalid = result && "field" in result ? result : undefined;
  const fieldProps = (name: "password" | "confirm") =>
    invalid?.field === name ? { "aria-invalid": true, "aria-describedby": `${name}-error` } : { "aria-describedby": name === "password" ? "password-help" : undefined };
  return (
    <AuthShell title="Terima undangan" description={`Undangan untuk ${invitation.email} sebagai ${role}. Buat kata sandi untuk akun ini.`}>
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
