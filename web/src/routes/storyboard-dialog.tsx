import { useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Textarea } from "@/design-system/ui/textarea";
import { estimateText, type CreateResult, type StoryboardEstimate } from "@/routes/storyboard-form";

type Props = {
  brandId: number;
  campaignId: number;
  /** Present only for roles that may see cost. */
  estimate?: StoryboardEstimate;
  trigger: React.ReactElement;
};

/** "Buat Storyboard": the core message, how to start and the number of Variants. Saving opens the new storyboard. */
export function StoryboardDialog({ trigger, ...form }: Props) {
  return (
    <Dialog>
      <DialogTrigger render={trigger} />
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Buat Storyboard</DialogTitle>
          <DialogDescription>Satu pesan inti menjadi satu Ad. Setiap Variant hanya berbeda di Shot hook dan CTA-nya.</DialogDescription>
        </DialogHeader>
        <StoryboardForm {...form} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and empty fields.
function StoryboardForm({ brandId, campaignId, estimate }: Omit<Props, "trigger">) {
  const fetcher = useFetcher<CreateResult>();
  const errors = fetcher.data?.errors ?? {};
  const [variants, setVariants] = useState("3");
  const count = Number(variants);
  const bad = (f: "coreMessage" | "variants") => (errors[f] ? ({ "aria-invalid": true, "aria-describedby": `storyboard-${f}-error` } as const) : {});
  return (
    <fetcher.Form method="post" action={`/brands/${brandId}/campaigns/${campaignId}/storyboards`} noValidate className="flex flex-col gap-6">
      {errors.form ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{errors.form}</AlertDescription>
          {fetcher.data?.retry ? (
            <Button type="submit" variant="outline" size="sm" className="mt-2 w-fit max-md:h-11">
              Coba lagi
            </Button>
          ) : null}
        </Alert>
      ) : null}
      <FieldGroup>
        <Field data-invalid={errors.coreMessage ? true : undefined}>
          <FieldLabel htmlFor="storyboard-message">Pesan inti</FieldLabel>
          <Textarea id="storyboard-message" name="coreMessage" maxLength={500} autoFocus {...bad("coreMessage")} />
          <FieldDescription>Satu kalimat yang harus diingat penonton dari Ad ini.</FieldDescription>
          {errors.coreMessage ? <FieldError id="storyboard-coreMessage-error">{errors.coreMessage}</FieldError> : null}
        </Field>
        <FieldSet>
          <FieldLegend variant="label">Cara memulai</FieldLegend>
          <RadioGroup name="mode" defaultValue="manual" aria-label="Cara memulai">
            <Field orientation="horizontal">
              <RadioGroupItem id="storyboard-mode-manual" value="manual" />
              <FieldLabel htmlFor="storyboard-mode-manual" className="font-normal">
                Tulis sendiri
              </FieldLabel>
            </Field>
            <Field orientation="horizontal">
              <RadioGroupItem id="storyboard-mode-ai" value="ai" />
              <FieldLabel htmlFor="storyboard-mode-ai" className="font-normal">
                Draf dengan AI
              </FieldLabel>
            </Field>
          </RadioGroup>
          <FieldDescription>
            Tulis sendiri membuat Shot kosong dengan urutan Workflow V2: hook, product reveal, demonstration, result detail, CTA. Draf dengan AI menulis Shot dari brief, Character, SKU, Scene, dan Approved Claim
            yang berlaku. Hasilnya selalu draf: Anda memeriksanya dan mengunci versinya sebelum produksi, dan setiap draf memanggil penyedia AI satu kali.
          </FieldDescription>
        </FieldSet>
        <Field data-invalid={errors.variants ? true : undefined}>
          <FieldLabel htmlFor="storyboard-variants">Jumlah Variant (X)</FieldLabel>
          <Input
            id="storyboard-variants"
            name="variants"
            type="number"
            inputMode="numeric"
            min={1}
            max={10}
            value={variants}
            onChange={(e) => setVariants(e.target.value)}
            className="max-md:h-11"
            {...bad("variants")}
          />
          {estimate && Number.isInteger(count) && count >= 1 && count <= 10 ? (
            <FieldDescription>
              Perkiraan biaya {estimateText(estimate, count)} untuk {count} Variant. Hanya informasi: biaya tidak pernah menghalangi pekerjaan, dan Shot yang dibagikan dihitung sekali.
            </FieldDescription>
          ) : (
            <FieldDescription>Antara 1 dan 10 Variant.</FieldDescription>
          )}
          {errors.variants ? <FieldError id="storyboard-variants-error">{errors.variants}</FieldError> : null}
        </Field>
      </FieldGroup>
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" loading={fetcher.state !== "idle"} className="max-md:h-11">
          Buat Storyboard
        </Button>
      </div>
    </fetcher.Form>
  );
}
