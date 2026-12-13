import { Form, redirect, useActionData, useNavigation, useSearchParams, type ActionFunctionArgs } from "react-router";

import { api, setCsrfToken } from "@/api/client";
import { StudioMark } from "@/components/studio-mark";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import { errorMessage } from "@/messages";

export async function loginAction({ request }: ActionFunctionArgs) {
  const form = await request.formData();
  const { data, error } = await api.POST("/session", {
    body: { email: String(form.get("email") ?? ""), password: String(form.get("password") ?? "") },
  });
  if (error || !data) return { error: errorMessage(error?.error) };
  setCsrfToken(data.csrfToken);
  // `next` lets a page send the person to sign in and come back (an Invitation link, for one); only paths in this app qualify.
  const next = new URL(request.url).searchParams.get("next");
  if (next && /^\/[^/\\]/.test(next)) {
    // A full page load, not a client-side redirect: an Invitation link's #token must reach the next page's loader.
    window.location.assign(next);
    return null;
  }
  return redirect("/clients");
}

export function LoginPage() {
  const result = useActionData<typeof loginAction>();
  const submitting = useNavigation().state === "submitting";
  const [params] = useSearchParams();
  return (
    <AuthShell title="Masuk ke Studio">
      {params.get("accepted") ? (
        <Alert role="status">
          <AlertDescription>Kata sandi tersimpan. Masuk dengan email dan kata sandi baru Anda.</AlertDescription>
        </Alert>
      ) : null}
      {result?.error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{result.error}</AlertDescription>
        </Alert>
      ) : null}
      <Form method="post" noValidate className="flex flex-col gap-6">
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="email">Email</FieldLabel>
            <Input id="email" name="email" type="email" autoComplete="username" required className="max-md:h-11" />
          </Field>
          <Field>
            <FieldLabel htmlFor="password">Kata sandi</FieldLabel>
            <Input id="password" name="password" type="password" autoComplete="current-password" required className="max-md:h-11" />
          </Field>
        </FieldGroup>
        <Button type="submit" disabled={submitting} className="max-md:h-11">
          {submitting ? <Spinner data-icon="inline-start" /> : null}
          Masuk
        </Button>
      </Form>
    </AuthShell>
  );
}

/** Centered single-card frame shared by the signed-out pages. */
export function AuthShell(props: { title: string; description?: string; children: React.ReactNode }) {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-8 p-4">
      <StudioMark />
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>
            <h1 className="text-xl font-bold tracking-tight">{props.title}</h1>
          </CardTitle>
          {props.description ? <CardDescription>{props.description}</CardDescription> : null}
        </CardHeader>
        <CardContent className="flex flex-col gap-4">{props.children}</CardContent>
      </Card>
    </main>
  );
}
