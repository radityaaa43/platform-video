import { Form, redirect, useActionData, useLoaderData, useNavigation, type ActionFunctionArgs } from "react-router";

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
  const { data, error } = await api.POST("/invitations/lookup", { body: { token: tokenFromHash() } });
  if (error || !data) return { invitation: null, error: errorMessage(error?.error) };
  return { invitation: data, error: null };
}

export async function invitationAction({ request }: ActionFunctionArgs) {
  const form = await request.formData();
  const password = String(form.get("password") ?? "");
  if (password.length < 12) return { field: "Kata sandi minimal 12 karakter." };
  if (password !== form.get("confirm")) return { field: "Kedua kata sandi belum sama. Ketik ulang kata sandi yang sama." };
  const { error } = await api.POST("/invitations/accept", { body: { token: tokenFromHash(), password } });
  if (error) return { error: errorMessage(error.error) };
  return redirect("/login?accepted=1");
}

export function InvitationPage() {
  const { invitation, error } = useLoaderData<typeof invitationLoader>();
  const result = useActionData<typeof invitationAction>();
  const submitting = useNavigation().state === "submitting";

  if (!invitation) {
    return (
      <AuthShell title="Undangan tidak bisa dipakai" description="Tautan ini tidak bisa membuat akun.">
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      </AuthShell>
    );
  }
  const role = roleLabel[invitation.agencyRole] ?? invitation.agencyRole;
  const fieldError = result && "field" in result ? result.field : undefined;
  return (
    <AuthShell title="Terima undangan" description={`Undangan untuk ${invitation.email} sebagai ${role}. Buat kata sandi untuk akun ini.`}>
      {result && "error" in result ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{result.error}</AlertDescription>
        </Alert>
      ) : null}
      <Form method="post" className="flex flex-col gap-6">
        <FieldGroup>
          <Field data-invalid={fieldError ? true : undefined}>
            <FieldLabel htmlFor="password">Kata sandi baru</FieldLabel>
            <Input id="password" name="password" type="password" autoComplete="new-password" minLength={12} maxLength={128} required aria-invalid={fieldError ? true : undefined} aria-describedby="password-help" />
            <FieldDescription id="password-help">Minimal 12 karakter.</FieldDescription>
          </Field>
          <Field data-invalid={fieldError ? true : undefined}>
            <FieldLabel htmlFor="confirm">Ulangi kata sandi</FieldLabel>
            <Input id="confirm" name="confirm" type="password" autoComplete="new-password" required aria-invalid={fieldError ? true : undefined} />
            {fieldError ? <FieldError>{fieldError}</FieldError> : null}
          </Field>
        </FieldGroup>
        <Button type="submit" disabled={submitting}>
          {submitting ? <Spinner data-icon="inline-start" /> : null}
          Simpan kata sandi
        </Button>
      </Form>
    </AuthShell>
  );
}
