import { useEffect, useState } from "react";
import { useFetcher } from "react-router";

import type { components } from "@/api/schema";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Spinner } from "@/design-system/ui/spinner";
import { Textarea } from "@/design-system/ui/textarea";
import { toLocalInput, type RightsResult } from "@/routes/rights-format";

export type Product = components["schemas"]["Product"];
export type ClaimVersion = components["schemas"]["ClaimVersion"];

type Props = {
  title: string;
  description: string;
  submitLabel: string;
  /** Hidden form fields that tell the route action which request this is. */
  hidden: Record<string, string>;
  products: Product[];
  /** The version the form starts from; a new Claim starts empty. */
  from?: ClaimVersion;
  trigger: React.ReactElement;
};

/** A button that opens the Approved Claim form, which posts to the current route's action. */
export function ClaimDialog({ trigger, ...form }: Props) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={trigger} />
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{form.title}</DialogTitle>
          <DialogDescription>{form.description}</DialogDescription>
        </DialogHeader>
        <ClaimForm {...form} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and the right starting values.
function ClaimForm({ submitLabel, hidden, products, from, onDone }: Omit<Props, "trigger" | "title" | "description"> & { onDone: () => void }) {
  const fetcher = useFetcher<RightsResult>();
  const [kind, setKind] = useState(from?.scope.kind ?? "brand");
  const submitting = fetcher.state !== "idle";
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      {Object.entries(hidden).map(([name, value]) => (
        <input key={name} type="hidden" name={name} value={value} />
      ))}
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="claim-text">Teks klaim</FieldLabel>
          <Textarea id="claim-text" name="text" defaultValue={from?.text} maxLength={500} autoFocus />
        </Field>
        <Field>
          <FieldLabel htmlFor="claim-sources">Sumber</FieldLabel>
          <Textarea id="claim-sources" name="sources" defaultValue={from?.sources.join("\n")} aria-describedby="claim-sources-hint" />
          <FieldDescription id="claim-sources-hint">Satu sumber per baris, misalnya nama dokumen atau hasil uji.</FieldDescription>
        </Field>
        <FieldSet>
          <FieldLegend variant="label">Cakupan</FieldLegend>
          <RadioGroup name="scopeKind" value={kind} onValueChange={setKind} aria-label="Cakupan">
            {[
              ["brand", "Seluruh Brand"],
              ["products", "Product tertentu"],
              ["skus", "SKU tertentu"],
            ].map(([value, label]) => (
              <Field key={value} orientation="horizontal">
                <RadioGroupItem id={`scope-${value}`} value={value} />
                <FieldLabel htmlFor={`scope-${value}`} className="font-normal">
                  {label}
                </FieldLabel>
              </Field>
            ))}
          </RadioGroup>
        </FieldSet>
        {kind === "products" ? (
          <FieldSet>
            <FieldLegend variant="label">Pilih Product</FieldLegend>
            {products.length === 0 ? <FieldDescription>Belum ada Product di Brand ini.</FieldDescription> : null}
            {products.map((p) => (
              <Field key={p.id} orientation="horizontal">
                <Checkbox id={`product-${p.id}`} name="productId" value={String(p.id)} defaultChecked={from?.scope.productIds.includes(p.id)} />
                <FieldLabel htmlFor={`product-${p.id}`} className="font-normal">
                  {p.name}
                </FieldLabel>
              </Field>
            ))}
          </FieldSet>
        ) : null}
        {kind === "skus" ? (
          <FieldSet>
            <FieldLegend variant="label">Pilih SKU</FieldLegend>
            {products.every((p) => p.skus.length === 0) ? <FieldDescription>Belum ada SKU di Brand ini.</FieldDescription> : null}
            {products.flatMap((p) =>
              p.skus.map((k) => (
                <Field key={k.id} orientation="horizontal">
                  <Checkbox id={`sku-${k.id}`} name="skuId" value={String(k.id)} defaultChecked={from?.scope.skuIds.includes(k.id)} />
                  <FieldLabel htmlFor={`sku-${k.id}`} className="font-normal">
                    {p.name} / {k.name}
                  </FieldLabel>
                </Field>
              )),
            )}
          </FieldSet>
        ) : null}
        <Field>
          <FieldLabel htmlFor="claim-from">Berlaku mulai</FieldLabel>
          <Input id="claim-from" name="validFrom" type="datetime-local" defaultValue={from ? toLocalInput(from.validFrom) : undefined} className="max-md:h-11" />
        </Field>
        <Field>
          <FieldLabel htmlFor="claim-until">Berlaku sampai</FieldLabel>
          <Input id="claim-until" name="validUntil" type="datetime-local" defaultValue={from ? toLocalInput(from.validUntil) : undefined} className="max-md:h-11" />
        </Field>
      </FieldGroup>
      <Button type="submit" disabled={submitting} className="max-md:h-11">
        {submitting ? <Spinner data-icon="inline-start" /> : null}
        {submitLabel}
      </Button>
    </fetcher.Form>
  );
}
