import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useFetcher, useParams } from "react-router";

import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { Stepper } from "@/design-system/components/stepper";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet, RequiredMark } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { calendarDate } from "@/lib/format";
import { UnsavedWork, useKept, type UnsavedWorkRef } from "@/lib/unsaved-work";
import { channelLabels, channelsText, characterLabel, languageLabels, readCampaign, type Campaign, type CampaignField, type CampaignOptions, type CampaignResult } from "@/routes/campaign-form";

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
  const { brandId } = useParams();
  const item = form.from ? `campaign:${form.from.id}` : `new-campaign:${brandId}`;
  // After a session that ended with this form open, the form opens again with what was typed.
  const [open, setOpen] = useState(useKept(item) !== null);
  const unsaved = useRef<UnsavedWorkRef>(null);
  const { savedMessage } = form;
  // A new Campaign pins a Character and SKUs, so a Brand without them is told before the first field, not after ten.
  const missing = form.from ? [] : missingPrerequisites(form.options);
  const onDone = useCallback(() => {
    setOpen(false);
    toast(savedMessage);
  }, [savedMessage]);
  return (
    <Dialog open={open} onOpenChange={(next) => (!next && unsaved.current ? unsaved.current.leave(() => setOpen(false)) : setOpen(next))}>
      <DialogTrigger render={trigger} />
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{form.title}</DialogTitle>
          <DialogDescription>{form.description}</DialogDescription>
        </DialogHeader>
        {missing.length > 0 ? <MissingPrerequisites missing={missing} /> : <CampaignForm {...form} item={item} unsaved={unsaved} onDone={onDone} />}
      </DialogContent>
    </Dialog>
  );
}

function missingPrerequisites({ characters, skus }: CampaignOptions) {
  return [
    {
      title: "Character terkunci",
      description: "Buat Character lalu kunci satu versinya; Anda perlu satu Voice dan dua Scene. Character milik Agency juga bisa dipakai dengan Izin pakai.",
      page: "characters",
      action: "Buka Character",
      ok: characters.length > 0,
    },
    { title: "SKU", description: "Tambahkan Product dan SKU yang akan dipromosikan, beserta foto referensinya.", page: "products", action: "Buka Product", ok: skus.length > 0 },
  ].filter((p) => !p.ok);
}

function MissingPrerequisites({ missing }: { missing: ReturnType<typeof missingPrerequisites> }) {
  const { brandId } = useParams();
  return (
    <div className="flex flex-col gap-4">
      <p>Brand ini belum siap untuk Campaign. Lengkapi dulu yang berikut:</p>
      <DataList>
        {missing.map((p) => (
          <DataListRow
            key={p.page}
            title={p.title}
            meta={p.description}
            trailing={
              <Button variant="outline" className="max-md:h-11" render={<Link to={`/brands/${brandId}/${p.page}`} />}>
                {p.action}
              </Button>
            }
          />
        ))}
      </DataList>
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Tutup</DialogClose>
      </div>
    </div>
  );
}

const steps = [
  { id: "brief", label: "Brief" },
  { id: "character-sku", label: "Character dan SKU" },
  { id: "review", label: "Tinjau" },
];
const last = steps.length - 1;
// The form fields each step asks for, so "Lanjut" checks only what the person has just filled in.
const stepFields: CampaignField[][] = [
  ["name", "goal", "audience", "channels", "targetDurationSeconds", "deliverableTarget", "deadline", "language", "tone", "cta"],
  ["defaultCharacterVersionId", "skuIds"],
  [],
];
type Errors = Partial<Record<CampaignField | "form", string>>;

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and the right starting values.
// All three steps stay in the form (the other two are hidden), so one submit posts the whole brief.
function CampaignForm({ submitLabel, options, from, item, unsaved, onDone }: Omit<Props, "trigger" | "title" | "description" | "savedMessage"> & { item: string; unsaved: React.Ref<UnsavedWorkRef>; onDone: () => void }) {
  const kept = useKept(item);
  const was = kept?.values;
  const fetcher = useFetcher<CampaignResult>();
  const submitting = fetcher.state !== "idle";
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);

  const formRef = useRef<HTMLFormElement>(null);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const moved = useRef(false);
  const [step, setStep] = useState(0);
  const [errors, setErrors] = useState<Errors>({});
  const [review, setReview] = useState<FormData | null>(null);

  // A server answer with field errors shows them and takes the person to the first step that has one.
  const [answer, setAnswer] = useState(fetcher.data);
  if (fetcher.data !== answer) {
    setAnswer(fetcher.data);
    if (fetcher.data && "errors" in fetcher.data) {
      setErrors(fetcher.data.errors);
      const at = stepFields.findIndex((fields) => fields.some((f) => fetcher.data && "errors" in fetcher.data && fetcher.data.errors[f]));
      if (at >= 0) setStep(at);
    }
  }
  // A new step is announced by moving focus to its heading; an error moves it to the first field that needs attention.
  useEffect(() => {
    if (moved.current) headingRef.current?.focus();
  }, [step]);
  useEffect(() => {
    formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [errors]);

  // A pinned Character the Brand no longer has a Usage Grant for is not offered, but the form must still show it.
  const characters = [...options.characters];
  if (from && !characters.some((c) => c.versionId === from.defaultCharacter.versionId)) characters.push(from.defaultCharacter);
  const items = characters.map((c) => ({ value: String(c.versionId), label: characterLabel(c) }));
  const [version, setVersion] = useState<string | null>(was ? was.get("defaultCharacterVersionId") || null : from ? String(from.defaultCharacter.versionId) : null);

  const bad = (f: CampaignField) => (errors[f] ? ({ "aria-invalid": true, "aria-describedby": `campaign-${f}-error` } as const) : {});
  const message = (f: CampaignField) => (errors[f] ? <FieldError id={`campaign-${f}-error`}>{errors[f]}</FieldError> : null);
  const chosenSkus = new Set(was ? was.getAll("skuId").map(Number) : from?.skus.map((k) => k.id));

  const go = (to: number) => {
    moved.current = true;
    setStep(to);
  };
  const next = () => {
    const data = new FormData(formRef.current!);
    const read = readCampaign(data);
    const found = "errors" in read ? Object.fromEntries(Object.entries(read.errors).filter(([f]) => stepFields[step]!.includes(f as CampaignField))) : {};
    setErrors(found);
    if (Object.keys(found).length > 0) return;
    if (step + 1 === last) setReview(data);
    go(step + 1);
  };

  const skuName = (id: number) => {
    const k = [...options.skus, ...(from?.skus ?? [])].find((o) => o.id === id);
    return k ? `${k.productName} / ${k.name}` : `SKU ${id}`;
  };
  const value = (name: string) => String(review?.get(name) ?? "");
  const summary = [
    { label: "Nama Campaign", value: value("name") },
    { label: "Tujuan", value: value("goal") },
    { label: "Audiens", value: value("audience") },
    { label: "Channel", value: channelsText(review?.getAll("channel").map(String) ?? []) },
    { label: "Durasi target", value: `${value("targetDurationSeconds")} detik` },
    { label: "Jumlah Deliverable", value: value("deliverableTarget") },
    { label: "Tenggat", value: /^\d{4}-\d{2}-\d{2}$/.test(value("deadline")) ? calendarDate(value("deadline")) : value("deadline") },
    { label: "Bahasa video", value: languageLabels[value("language")] ?? value("language") },
    { label: "Tone", value: value("tone") },
    { label: "CTA", value: value("cta") },
    { label: "Character default", value: items.find((i) => i.value === version)?.label ?? "" },
    { label: "SKU", value: (review?.getAll("skuId").map((id) => skuName(Number(id))) ?? []).join(", ") },
  ];

  return (
    <fetcher.Form
      ref={formRef}
      method="post"
      noValidate
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        // Enter in a field moves on to the next step; only the last step posts.
        if (step === last) return;
        e.preventDefault();
        next();
      }}
    >
      <UnsavedWork ref={unsaved} item={item} kept={kept} saved={fetcher.data && "ok" in fetcher.data} />
      <Stepper steps={steps} current={step} label="Langkah membuat Campaign" />
      <h3 ref={headingRef} tabIndex={-1} className="text-section outline-none">
        Langkah {step + 1} dari {steps.length}: {steps[step]!.label}
      </h3>
      {errors.form ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{errors.form}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup hidden={step !== 0}>
        <p className="text-meta text-muted-foreground">
          Kolom bertanda <span className="text-destructive">*</span> wajib diisi.
        </p>
        <Field data-invalid={errors.name ? true : undefined}>
          <FieldLabel htmlFor="campaign-name" required>
            Nama Campaign
          </FieldLabel>
          <Input id="campaign-name" name="name" defaultValue={was?.get("name") ?? from?.name} maxLength={100} autoComplete="off" autoFocus aria-required="true" className="max-md:h-11" {...bad("name")} />
          {message("name")}
        </Field>
        <Field data-invalid={errors.goal ? true : undefined}>
          <FieldLabel htmlFor="campaign-goal" required>
            Tujuan
          </FieldLabel>
          <Textarea id="campaign-goal" name="goal" defaultValue={was?.get("goal") ?? from?.goal} maxLength={1000} aria-required="true" {...bad("goal")} />
          {message("goal")}
        </Field>
        <Field data-invalid={errors.audience ? true : undefined}>
          <FieldLabel htmlFor="campaign-audience" required>
            Audiens
          </FieldLabel>
          <Textarea id="campaign-audience" name="audience" defaultValue={was?.get("audience") ?? from?.audience} maxLength={1000} aria-required="true" {...bad("audience")} />
          {message("audience")}
        </Field>
        <FieldSet data-invalid={errors.channels ? true : undefined}>
          <FieldLegend variant="label">
            Channel <RequiredMark />
          </FieldLegend>
          {Object.entries(channelLabels).map(([value, label]) => (
            <Field key={value} orientation="horizontal">
              <Checkbox id={`campaign-channel-${value}`} name="channel" value={value} defaultChecked={was ? was.has("channel", value) : from?.channels.includes(value as "instagram" | "tiktok")} {...bad("channels")} />
              <FieldLabel htmlFor={`campaign-channel-${value}`} className="font-normal">
                {label}
              </FieldLabel>
            </Field>
          ))}
          {message("channels")}
        </FieldSet>
        <div className="grid gap-6 sm:grid-cols-2">
          <Field data-invalid={errors.targetDurationSeconds ? true : undefined}>
            <FieldLabel htmlFor="campaign-duration" required>
              Durasi target (detik)
            </FieldLabel>
            <Input id="campaign-duration" name="targetDurationSeconds" type="number" inputMode="numeric" min={5} max={180} defaultValue={was?.get("targetDurationSeconds") ?? from?.targetDurationSeconds ?? 30} aria-required="true" className="max-md:h-11" {...bad("targetDurationSeconds")} />
            {message("targetDurationSeconds")}
          </Field>
          <Field data-invalid={errors.deliverableTarget ? true : undefined}>
            <FieldLabel htmlFor="campaign-deliverables" required>
              Jumlah Deliverable
            </FieldLabel>
            <Input id="campaign-deliverables" name="deliverableTarget" type="number" inputMode="numeric" min={1} max={1000} defaultValue={was?.get("deliverableTarget") ?? from?.deliverableTarget} aria-required="true" className="max-md:h-11" {...bad("deliverableTarget")} />
            {message("deliverableTarget")}
          </Field>
          <Field data-invalid={errors.deadline ? true : undefined}>
            <FieldLabel htmlFor="campaign-deadline" required>
              Tenggat
            </FieldLabel>
            <Input id="campaign-deadline" name="deadline" type="date" defaultValue={was?.get("deadline") ?? from?.deadline} aria-required="true" className="max-md:h-11" {...bad("deadline")} />
            {message("deadline")}
          </Field>
          <FieldSet data-invalid={errors.language ? true : undefined}>
            <FieldLegend variant="label">Bahasa video</FieldLegend>
            <RadioGroup name="language" defaultValue={was?.get("language") ?? from?.language ?? "id"} aria-label="Bahasa video">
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
            <FieldLabel htmlFor="campaign-tone" required>
              Tone
            </FieldLabel>
            <Input id="campaign-tone" name="tone" defaultValue={was?.get("tone") ?? from?.tone} maxLength={300} autoComplete="off" aria-required="true" className="max-md:h-11" {...bad("tone")} />
            {message("tone")}
          </Field>
          <Field data-invalid={errors.cta ? true : undefined}>
            <FieldLabel htmlFor="campaign-cta" required>
              CTA
            </FieldLabel>
            <Input id="campaign-cta" name="cta" defaultValue={was?.get("cta") ?? from?.cta} maxLength={300} autoComplete="off" aria-required="true" className="max-md:h-11" {...bad("cta")} />
            {message("cta")}
          </Field>
        </div>
      </FieldGroup>
      <FieldGroup hidden={step !== 1}>
        <p className="text-meta text-muted-foreground">
          Kolom bertanda <span className="text-destructive">*</span> wajib diisi.
        </p>
        <Field data-invalid={errors.defaultCharacterVersionId ? true : undefined}>
          <FieldLabel htmlFor="campaign-character" required>
            Character default
          </FieldLabel>
          <input type="hidden" name="defaultCharacterVersionId" value={version ?? ""} />
          <Select items={items} value={version} onValueChange={setVersion}>
            <SelectTrigger id="campaign-character" className="w-full max-md:h-11" aria-required="true" {...bad("defaultCharacterVersionId")}>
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
          <FieldDescription>Hanya versi Character yang terkunci, milik Brand atau dengan Usage Grant yang berlaku. Semua Variant memakainya.</FieldDescription>
          {message("defaultCharacterVersionId")}
        </Field>
        <FieldSet data-invalid={errors.skuIds ? true : undefined}>
          <FieldLegend variant="label">
            SKU <RequiredMark />
          </FieldLegend>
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
      {step === last ? (
        <div className="flex flex-col gap-4">
          <p className="text-meta text-muted-foreground">{from ? "Periksa brief ini. Pilih Kembali untuk mengubah sesuatu; perubahan tersimpan setelah Anda menyimpannya." : "Periksa brief ini. Pilih Kembali untuk mengubah sesuatu; Campaign baru tersimpan setelah Anda menyimpannya."}</p>
          <DetailList items={summary} />
        </div>
      ) : null}
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        {step === 0 ? (
          <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        ) : (
          <Button type="button" variant="outline" className="max-md:h-11" onClick={() => go(step - 1)}>
            Kembali
          </Button>
        )}
        {step < last ? (
          <Button key="next" type="submit" className="max-md:h-11">
            Lanjut
          </Button>
        ) : (
          <Button key="save" type="submit" loading={submitting} className="max-md:h-11">
            {submitLabel}
          </Button>
        )}
      </div>
    </fetcher.Form>
  );
}
