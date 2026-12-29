import { useCallback, useEffect, useId, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";

/** What a library route action answers a FormDialog with; `field` says which input the error belongs to. */
export type FormResult = { ok: true } | { error: string; field?: string };

export type FieldSpec = {
  type: "text" | "textarea" | "file" | "select" | "radio" | "datetime-local";
  name: string;
  label: string;
  /** A textarea's hint may follow what is typed, such as the price of the text. */
  hint?: string | ((value: string) => string);
  /** File fields: the MIME types the picker offers. */
  accept?: string;
  /** Select and radio fields; a radio group starts with no answer unless `defaultValue` gives one. */
  options?: { value: string; label: string }[];
  defaultValue?: string;
};

type Props = {
  title: string;
  description: React.ReactNode;
  submitLabel: string;
  trigger: React.ReactElement;
  fields: FieldSpec[];
  /** Extra form fields that tell the route action which request this is. */
  hidden: Record<string, string>;
  /** The one-line confirmation shown after a save. */
  savedMessage: string;
};

/** A button that opens a form of text, long text, file and choice fields posting to the current route's action. */
export function FormDialog({ trigger, ...form }: Props) {
  const [open, setOpen] = useState(false);
  const { savedMessage } = form;
  // Stable, so the form's effect runs once per save.
  const onDone = useCallback(() => {
    setOpen(false);
    toast(savedMessage);
  }, [savedMessage]);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={trigger} />
      <DialogContent className="max-h-[90svh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{form.title}</DialogTitle>
          <DialogDescription>{form.description}</DialogDescription>
        </DialogHeader>
        <LibraryForm {...form} onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and an empty form.
function LibraryForm({ submitLabel, hidden, fields, onDone }: Pick<Props, "submitLabel" | "hidden" | "fields"> & { onDone: () => void }) {
  const fetcher = useFetcher<FormResult>();
  const uid = useId();
  const submitting = fetcher.state !== "idle";
  const [typed, setTyped] = useState<Record<string, string>>({});
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" encType="multipart/form-data" noValidate className="flex flex-col gap-6">
      {Object.entries(hidden).map(([name, value]) => (
        <input key={name} type="hidden" name={name} value={value} />
      ))}
      {failure && !failure.field ? (
        <Alert variant="destructive">
          <AlertDescription>{failure.error}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        {fields.map((f, i) => {
          const id = `${uid}-${f.name}`;
          const live = typeof f.hint === "function";
          const hint = typeof f.hint === "function" ? f.hint(typed[f.name] ?? f.defaultValue ?? "") : f.hint;
          const error = failure && failure.field === f.name ? failure.error : undefined;
          const describedBy = [hint ? `${id}-hint` : null, error ? `${id}-error` : null].filter(Boolean).join(" ") || undefined;
          const invalid = error ? ({ "aria-invalid": true } as const) : {};
          if (f.type === "radio")
            return (
              <FieldSet key={f.name} data-invalid={error ? true : undefined}>
                <FieldLegend variant="label">{f.label}</FieldLegend>
                {hint ? <FieldDescription id={`${id}-hint`}>{hint}</FieldDescription> : null}
                <RadioGroup name={f.name} defaultValue={f.defaultValue} aria-label={f.label} aria-describedby={describedBy} {...invalid}>
                  {f.options?.map((o) => (
                    <Field key={o.value} orientation="horizontal" className="max-md:min-h-11">
                      <RadioGroupItem id={`${id}-${o.value}`} value={o.value} {...invalid} />
                      <FieldLabel htmlFor={`${id}-${o.value}`}>{o.label}</FieldLabel>
                    </Field>
                  ))}
                </RadioGroup>
                {error ? <FieldError id={`${id}-error`}>{error}</FieldError> : null}
              </FieldSet>
            );
          return (
            <Field key={f.name} data-invalid={error ? true : undefined}>
              <FieldLabel htmlFor={id}>{f.label}</FieldLabel>
              {f.type === "textarea" ? (
                <Textarea id={id} name={f.name} defaultValue={f.defaultValue} onChange={live ? (e) => setTyped((t) => ({ ...t, [f.name]: e.target.value })) : undefined} aria-describedby={describedBy} {...invalid} />
              ) : f.type === "select" ? (
                <Select name={f.name} items={f.options} defaultValue={f.defaultValue ?? f.options?.[0]?.value}>
                  <SelectTrigger id={id} className="w-full max-md:h-11" aria-describedby={describedBy} {...invalid}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      {f.options?.map((o) => (
                        <SelectItem key={o.value} value={o.value}>
                          {o.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              ) : (
                <Input
                  id={id}
                  name={f.name}
                  type={f.type}
                  accept={f.accept}
                  defaultValue={f.type === "file" ? undefined : f.defaultValue}
                  autoComplete="off"
                  autoFocus={i === 0}
                  className="max-md:h-11"
                  aria-describedby={describedBy}
                  {...invalid}
                />
              )}
              {hint ? <FieldDescription id={`${id}-hint`}>{hint}</FieldDescription> : null}
              {error ? <FieldError id={`${id}-error`}>{error}</FieldError> : null}
            </Field>
          );
        })}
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
