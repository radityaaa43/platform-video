import { useCallback, useEffect, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { channelLabels, characterLabel, languageLabels, type Campaign, type CampaignField, type CampaignOptions, type CampaignResult } from "@/routes/campaign-form";

type Props = {
  title: string;
  description: string;
  submitLabel: string;
  savedMessage: string;
  options: CampaignOptions;
  /** The Campaign the form starts from; a new Campaign starts empty. */
  from?: Campaign;
  trigger: React.ReactElement;
};

/** A button that opens the Campaign brief form, which posts to the current route's action. */
export function CampaignDialog({ trigger, ...form }: Props) {
  const [open, setOpen] = useState(false);
  const { savedMessage } = form;
  const onDone = useCallback(() => {
    setOpen(false);
    toast(savedMessage);
  }, [savedMessage]);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={trigger} />
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{form.title}</DialogTitle>
          <DialogDescription>{form.description}</DialogDescription>
        </DialogHeader>
        <CampaignForm {...form} onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and the right starting values.
function CampaignForm({ submitLabel, options, from, onDone }: Omit<Props, "trigger" | "title" | "description" | "savedMessage"> & { onDone: () => void }) {
  const fetcher = useFetcher<CampaignResult>();
  const submitting = fetcher.state !== "idle";
  const errors = fetcher.data && "errors" in fetcher.data ? fetcher.data.errors : {};
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);

  // A pinned Character the Brand no longer has a Usage Grant for is not offered, but the form must still show it.
  const characters = [...options.characters];
  if (from && !characters.some((c) => c.versionId === from.defaultCharacter.versionId)) characters.push(from.defaultCharacter);
  const items = characters.map((c) => ({ value: String(c.versionId), label: characterLabel(c) }));
  const [version, setVersion] = useState<string | null>(from ? String(from.defaultCharacter.versionId) : null);

  const bad = (f: CampaignField) => (errors[f] ? ({ "aria-invalid": true, "aria-describedby": `campaign-${f}-error` } as const) : {});
  const message = (f: CampaignField) => (errors[f] ? <FieldError id={`campaign-${f}-error`}>{errors[f]}</FieldError> : null);
  const chosenSkus = new Set(from?.skus.map((k) => k.id));

  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      {errors.form ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{errors.form}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <Field data-invalid={errors.name ? true : undefined}>
          <FieldLabel htmlFor="campaign-name">Nama Campaign</FieldLabel>
          <Input id="campaign-name" name="name" defaultValue={from?.name} maxLength={100} autoComplete="off" autoFocus className="max-md:h-11" {...bad("name")} />
          {message("name")}
        </Field>
        <Field data-invalid={errors.goal ? true : undefined}>
          <FieldLabel htmlFor="campaign-goal">Tujuan</FieldLabel>
          <Textarea id="campaign-goal" name="goal" defaultValue={from?.goal} maxLength={1000} {...bad("goal")} />
          {message("goal")}
        </Field>
        <Field data-invalid={errors.audience ? true : undefined}>
          <FieldLabel htmlFor="campaign-audience">Audiens</FieldLabel>
          <Textarea id="campaign-audience" name="audience" defaultValue={from?.audience} maxLength={1000} {...bad("audience")} />
          {message("audience")}
        </Field>
        <FieldSet data-invalid={errors.channels ? true : undefined}>
          <FieldLegend variant="label">Channel</FieldLegend>
          {Object.entries(channelLabels).map(([value, label]) => (
            <Field key={value} orientation="horizontal">
              <Checkbox id={`campaign-channel-${value}`} name="channel" value={value} defaultChecked={from?.channels.includes(value as "instagram" | "tiktok")} {...bad("channels")} />
              <FieldLabel htmlFor={`campaign-channel-${value}`} className="font-normal">
                {label}
              </FieldLabel>
            </Field>
          ))}
          {message("channels")}
        </FieldSet>
        <div className="grid gap-6 sm:grid-cols-2">
          <Field data-invalid={errors.targetDurationSeconds ? true : undefined}>
            <FieldLabel htmlFor="campaign-duration">Durasi target (detik)</FieldLabel>
            <Input id="campaign-duration" name="targetDurationSeconds" type="number" inputMode="numeric" min={5} max={180} defaultValue={from?.targetDurationSeconds ?? 30} className="max-md:h-11" {...bad("targetDurationSeconds")} />
            {message("targetDurationSeconds")}
          </Field>
          <Field data-invalid={errors.deliverableTarget ? true : undefined}>
            <FieldLabel htmlFor="campaign-deliverables">Jumlah Deliverable</FieldLabel>
            <Input id="campaign-deliverables" name="deliverableTarget" type="number" inputMode="numeric" min={1} max={1000} defaultValue={from?.deliverableTarget} className="max-md:h-11" {...bad("deliverableTarget")} />
            {message("deliverableTarget")}
          </Field>
          <Field data-invalid={errors.deadline ? true : undefined}>
            <FieldLabel htmlFor="campaign-deadline">Tenggat</FieldLabel>
            <Input id="campaign-deadline" name="deadline" type="date" defaultValue={from?.deadline} className="max-md:h-11" {...bad("deadline")} />
            {message("deadline")}
          </Field>
          <FieldSet data-invalid={errors.language ? true : undefined}>
            <FieldLegend variant="label">Bahasa video</FieldLegend>
            <RadioGroup name="language" defaultValue={from?.language ?? "id"} aria-label="Bahasa video">
              {Object.entries(languageLabels).map(([value, label]) => (
                <Field key={value} orientation="horizontal">
                  <RadioGroupItem id={`campaign-language-${value}`} value={value} />
                  <FieldLabel htmlFor={`campaign-language-${value}`} className="font-normal">
                    {label}
                  </FieldLabel>
                </Field>
              ))}
            </RadioGroup>
            {message("language")}
          </FieldSet>
          <Field data-invalid={errors.tone ? true : undefined}>
            <FieldLabel htmlFor="campaign-tone">Tone</FieldLabel>
            <Input id="campaign-tone" name="tone" defaultValue={from?.tone} maxLength={300} autoComplete="off" className="max-md:h-11" {...bad("tone")} />
            {message("tone")}
          </Field>
          <Field data-invalid={errors.cta ? true : undefined}>
            <FieldLabel htmlFor="campaign-cta">CTA</FieldLabel>
            <Input id="campaign-cta" name="cta" defaultValue={from?.cta} maxLength={300} autoComplete="off" className="max-md:h-11" {...bad("cta")} />
            {message("cta")}
          </Field>
        </div>
        <Field data-invalid={errors.defaultCharacterVersionId ? true : undefined}>
          <FieldLabel htmlFor="campaign-character">Character default</FieldLabel>
          <input type="hidden" name="defaultCharacterVersionId" value={version ?? ""} />
          <Select items={items} value={version} onValueChange={setVersion}>
            <SelectTrigger id="campaign-character" className="w-full max-md:h-11" {...bad("defaultCharacterVersionId")}>
              <SelectValue placeholder="Pilih Character" />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {items.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <FieldDescription>
            {items.length === 0
              ? "Belum ada Character terkunci yang bisa dipakai Brand ini. Kunci satu versi Character, atau minta Usage Grant untuk Character milik Agency."
              : "Hanya versi Character yang terkunci, milik Brand atau dengan Usage Grant yang berlaku. Semua Variant memakainya."}
          </FieldDescription>
          {message("defaultCharacterVersionId")}
        </Field>
        <FieldSet data-invalid={errors.skuIds ? true : undefined}>
          <FieldLegend variant="label">SKU</FieldLegend>
          {options.skus.length === 0 ? <FieldDescription>Belum ada SKU di Brand ini. Tambahkan SKU di halaman Product.</FieldDescription> : null}
          {options.skus.map((k) => (
            <Field key={k.id} orientation="horizontal">
              <Checkbox id={`campaign-sku-${k.id}`} name="skuId" value={String(k.id)} defaultChecked={chosenSkus.has(k.id)} {...bad("skuIds")} />
              <FieldLabel htmlFor={`campaign-sku-${k.id}`} className="font-normal">
                {k.productName} / {k.name}
              </FieldLabel>
            </Field>
          ))}
          {message("skuIds")}
        </FieldSet>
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
