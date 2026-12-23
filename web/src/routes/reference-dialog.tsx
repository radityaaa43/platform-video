import { PlusIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";

/** What the SKU route action answers the import form with. */
export type ImportResult = { ok: true } | { error: string; field?: "file" };

/** A button that opens a one-file form posting to the current route's action. */
export function ReferenceDialog({ skuName }: { skuName: string }) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button className="max-md:h-11">
            <PlusIcon data-icon="inline-start" />
            Impor referensi
          </Button>
        }
      />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Impor referensi</DialogTitle>
          <DialogDescription>{`Berkas menjadi versi baru di referensi ${skuName}. Versi sebelumnya tidak berubah.`}</DialogDescription>
        </DialogHeader>
        <ImportForm onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and an empty form.
function ImportForm({ onDone }: { onDone: () => void }) {
  const fetcher = useFetcher<ImportResult>();
  const submitting = fetcher.state !== "idle";
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data : undefined;
  const error = failure?.field ? failure.error : undefined;
  const formError = failure?.field ? undefined : failure?.error;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" encType="multipart/form-data" noValidate className="flex flex-col gap-6">
      {formError ? (
        <Alert variant="destructive">
          <AlertDescription>{formError}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="file">Berkas referensi</FieldLabel>
          <Input
            id="file"
            name="file"
            type="file"
            accept="image/png,image/jpeg,video/mp4"
            autoFocus
            className="max-md:h-11"
            aria-describedby={error ? "file-hint file-error" : "file-hint"}
            {...(error ? { "aria-invalid": true } : {})}
          />
          <FieldDescription id="file-hint">
            Gambar PNG atau JPEG (sisi 256 sampai 8192 px), atau video MP4 H.264 hingga 60 detik. Ukuran paling besar 50 MB.
          </FieldDescription>
          {error ? <FieldError id="file-error">{error}</FieldError> : null}
        </Field>
      </FieldGroup>
      <Button type="submit" loading={submitting} className="max-md:h-11">
        Impor
      </Button>
    </fetcher.Form>
  );
}
