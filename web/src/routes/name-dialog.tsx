import { useCallback, useEffect, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { toast } from "@/design-system/ui/sonner";
import { refusal } from "@/messages";

/** What a route action answers a NameDialog with. */
export type NameResult = { ok: true } | { error: string; field?: "name" };

const maxName = 100;
const invalidName = `Isi nama, paling banyak ${maxName} karakter.`;

/** The trimmed name in the form, or null when it is empty or too long (the server checks again). */
export function readName(form: FormData): string | null {
  const name = String(form.get("name") ?? "").trim();
  const length = [...name].length; // code points, as the server counts them
  return length > 0 && length <= maxName ? name : null;
}

export const invalidNameResult: NameResult = { error: invalidName, field: "name" };

/** Indonesian message for a failed Client or Brand request. */
export function nameFailure(code: string | undefined): NameResult {
  return refusal(code, "name", code === "invalid_input" ? invalidName : undefined);
}

type Props = {
  title: string;
  description: string;
  label: string;
  submitLabel: string;
  /** Said aloud and on screen once the name is saved. */
  savedMessage?: string;
  trigger: React.ReactElement;
  /** Extra form fields that tell the route action which request this is. */
  hidden?: Record<string, string>;
  defaultName?: string;
};

/** A button that opens a one-field form posting to the current route's action. */
export function NameDialog({ trigger, ...form }: Props) {
  const [open, setOpen] = useState(false);
  const { savedMessage } = form;
  // Stable, so NameForm's effect runs once per save.
  const onDone = useCallback(() => {
    setOpen(false);
    if (savedMessage) toast(savedMessage);
  }, [savedMessage]);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={trigger} />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{form.title}</DialogTitle>
          <DialogDescription>{form.description}</DialogDescription>
        </DialogHeader>
        <NameForm
          {...form}
          onDone={onDone}
        />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and empty form.
function NameForm({ label, submitLabel, hidden, defaultName, onDone }: Omit<Props, "trigger" | "title" | "description" | "savedMessage"> & { onDone: () => void }) {
  const fetcher = useFetcher<NameResult>();
  const submitting = fetcher.state !== "idle";
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data : undefined;
  const error = failure?.field ? failure.error : undefined;
  const formError = failure?.field ? undefined : failure?.error;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      {Object.entries(hidden ?? {}).map(([name, value]) => (
        <input key={name} type="hidden" name={name} value={value} />
      ))}
      {formError ? (
        <Alert variant="destructive">
          <AlertDescription>{formError}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="name">{label}</FieldLabel>
          <Input
            id="name"
            name="name"
            autoComplete="off"
            defaultValue={defaultName}
            autoFocus
            className="max-md:h-11"
            {...(error ? { "aria-invalid": true, "aria-describedby": "name-error" } : {})}
          />
          {error ? <FieldError id="name-error">{error}</FieldError> : null}
        </Field>
      </FieldGroup>
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" loading={submitting} className="max-md:h-11">
          {submitLabel}
        </Button>
      </div>
    </fetcher.Form>
  );
}
