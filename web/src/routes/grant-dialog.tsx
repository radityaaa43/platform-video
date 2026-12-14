import { useEffect, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Spinner } from "@/design-system/ui/spinner";
import { Textarea } from "@/design-system/ui/textarea";
import { assetKindLabel, type RightsResult } from "@/routes/rights-format";

/** A button that opens the Usage Grant form, which posts to the current route's action. */
export function GrantDialog({ brandName, trigger }: { brandName: string; trigger: React.ReactElement }) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={trigger} />
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Catat Usage Grant</DialogTitle>
          <DialogDescription>Izin untuk {brandName} memakai Character atau Voice milik Agency. Wajah dan suara dicatat dan dicabut sendiri-sendiri.</DialogDescription>
        </DialogHeader>
        <GrantForm onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and empty form.
function GrantForm({ onDone }: { onDone: () => void }) {
  const fetcher = useFetcher<RightsResult>();
  const submitting = fetcher.state !== "idle";
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="create" />
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <FieldSet>
          <FieldLegend variant="label">Aset</FieldLegend>
          <RadioGroup name="assetKind" defaultValue="character" aria-label="Aset">
            {Object.entries(assetKindLabel).map(([value, label]) => (
              <Field key={value} orientation="horizontal">
                <RadioGroupItem id={`asset-${value}`} value={value} />
                <FieldLabel htmlFor={`asset-${value}`} className="font-normal">
                  {label}
                </FieldLabel>
              </Field>
            ))}
          </RadioGroup>
        </FieldSet>
        <Field>
          <FieldLabel htmlFor="grant-asset-id">ID Character atau Voice</FieldLabel>
          <Input id="grant-asset-id" name="assetId" type="number" inputMode="numeric" min={1} autoComplete="off" className="max-md:h-11" />
        </Field>
        <Field>
          <FieldLabel htmlFor="grant-scope">Lingkup izin</FieldLabel>
          <Textarea id="grant-scope" name="scope" maxLength={300} aria-describedby="grant-scope-hint" />
          <FieldDescription id="grant-scope-hint">Apa yang boleh dilakukan Brand, misalnya kampanye skincare di media sosial.</FieldDescription>
        </Field>
        <Field>
          <FieldLabel htmlFor="grant-from">Berlaku mulai</FieldLabel>
          <Input id="grant-from" name="validFrom" type="datetime-local" className="max-md:h-11" />
        </Field>
        <Field>
          <FieldLabel htmlFor="grant-until">Berlaku sampai</FieldLabel>
          <Input id="grant-until" name="validUntil" type="datetime-local" className="max-md:h-11" />
        </Field>
      </FieldGroup>
      <Button type="submit" disabled={submitting} className="max-md:h-11">
        {submitting ? <Spinner data-icon="inline-start" /> : null}
        Simpan Usage Grant
      </Button>
    </fetcher.Form>
  );
}
