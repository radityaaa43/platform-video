import { useCallback, useEffect, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { toast } from "@/design-system/ui/sonner";

/** What the Scene route action answers a SceneDialog with; `field` says which input the error belongs to. */
export type SceneResult = { ok: true } | { error: string; field?: "name" | "file" };

type Props = {
  title: string;
  description: string;
  submitLabel: string;
  trigger: React.ReactElement;
  /** Extra form fields that tell the route action which request this is. */
  hidden: Record<string, string>;
  /** Ask for the Scene's name as well as its image. */
  withName?: boolean;
  /** The one-line confirmation shown after a save. */
  savedMessage: string;
};

/** A button that opens an image form (with a name field when `withName`) posting to the current route's action. */
export function SceneDialog({ trigger, ...form }: Props) {
  const [open, setOpen] = useState(false);
  const { savedMessage } = form;
  // Stable, so SceneForm's effect runs once per save.
  const onDone = useCallback(() => {
    setOpen(false);
    toast(savedMessage);
  }, [savedMessage]);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={trigger} />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{form.title}</DialogTitle>
          <DialogDescription>{form.description}</DialogDescription>
        </DialogHeader>
        <SceneForm {...form} onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and an empty form.
function SceneForm({ submitLabel, hidden, withName, onDone }: Omit<Props, "trigger" | "title" | "description" | "savedMessage"> & { onDone: () => void }) {
  const fetcher = useFetcher<SceneResult>();
  const submitting = fetcher.state !== "idle";
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  const nameError = failure?.field === "name" ? failure.error : undefined;
  const fileError = failure?.field === "file" ? failure.error : undefined;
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
        {withName ? (
          <Field data-invalid={nameError ? true : undefined}>
            <FieldLabel htmlFor="scene-name">Nama Scene</FieldLabel>
            <Input
              id="scene-name"
              name="name"
              autoComplete="off"
              autoFocus
              className="max-md:h-11"
              {...(nameError ? { "aria-invalid": true, "aria-describedby": "scene-name-error" } : {})}
            />
            {nameError ? <FieldError id="scene-name-error">{nameError}</FieldError> : null}
          </Field>
        ) : null}
        <Field data-invalid={fileError ? true : undefined}>
          <FieldLabel htmlFor="scene-file">Gambar Scene</FieldLabel>
          <Input
            id="scene-file"
            name="file"
            type="file"
            accept="image/png,image/jpeg"
            autoFocus={!withName}
            className="max-md:h-11"
            aria-describedby={fileError ? "scene-file-hint scene-file-error" : "scene-file-hint"}
            {...(fileError ? { "aria-invalid": true } : {})}
          />
          <FieldDescription id="scene-file-hint">Gambar PNG atau JPEG dengan sisi 256 sampai 8192 px. Ukuran paling besar 50 MB.</FieldDescription>
          {fileError ? <FieldError id="scene-file-error">{fileError}</FieldError> : null}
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
