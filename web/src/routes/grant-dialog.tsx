import { useEffect, useRef, useState } from "react";
import { UserRoundIcon } from "lucide-react";
import { useFetcher } from "react-router";

import type { components } from "@/api/schema";
import { Thumbnail } from "@/design-system/components/thumbnail";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { Textarea } from "@/design-system/ui/textarea";
import { assetKindLabel, assetKindName, type GrantErrors, type GrantResult } from "@/routes/rights-format";

type Asset = components["schemas"]["GrantableAsset"];

/** A button that opens the Usage Grant form, which posts to the current route's action. */
export function GrantDialog({ brandName, assets, trigger }: { brandName: string; assets: Asset[]; trigger: React.ReactElement }) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={trigger} />
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Catat izin pakai</DialogTitle>
          <DialogDescription>Izin pakai untuk {brandName} atas Character atau Voice milik Agency. Wajah dan suara dicatat dan dicabut sendiri-sendiri.</DialogDescription>
        </DialogHeader>
        <GrantForm assets={assets} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and empty form.
function GrantForm({ assets, onDone }: { assets: Asset[]; onDone: () => void }) {
  const fetcher = useFetcher<GrantResult>();
  const submitting = fetcher.state !== "idle";
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const errors: GrantErrors = fetcher.data && "errors" in fetcher.data ? { ...fetcher.data.errors } : {};
  // A new kind or asset settles the asset error of the answer on screen, which may name the other kind.
  const [settled, setSettled] = useState<GrantResult>();
  if (settled === fetcher.data) delete errors.assetId;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  // Each answer moves focus to the first field that needs attention.
  const formRef = useRef<HTMLFormElement>(null);
  useEffect(() => {
    formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [fetcher.data]);

  const [kind, setKind] = useState<string>("character");
  const [assetId, setAssetId] = useState<string | null>(null);
  const choose = (id: string | null) => {
    setAssetId(id);
    setSettled(fetcher.data);
  };
  const kindName = assetKindName[kind];
  const choices = assets.filter((a) => a.assetKind === kind);
  const items = choices.map((a) => ({ value: String(a.assetId), label: a.name }));
  const chosen = choices.find((a) => String(a.assetId) === assetId);

  const bad = (f: keyof GrantErrors) => (errors[f] ? ({ "aria-invalid": true, "aria-describedby": `grant-${f}-error` } as const) : {});
  const message = (f: keyof GrantErrors) => (errors[f] ? <FieldError id={`grant-${f}-error`}>{errors[f]}</FieldError> : null);
  return (
    <fetcher.Form ref={formRef} method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="create" />
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <p className="text-meta text-muted-foreground">
          Kolom bertanda <span className="text-destructive">*</span> wajib diisi.
        </p>
        <FieldSet>
          <FieldLegend variant="label">Aset</FieldLegend>
          <RadioGroup
            name="assetKind"
            value={kind}
            onValueChange={(value: string) => {
              setKind(value);
              choose(null);
            }}
            aria-label="Aset"
          >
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
        <Field data-invalid={errors.assetId ? true : undefined}>
          <FieldLabel htmlFor="grant-asset" required>
            Nama {kindName}
          </FieldLabel>
          <input type="hidden" name="assetId" value={assetId ?? ""} />
          <Select items={items} value={assetId} onValueChange={choose}>
            <SelectTrigger id="grant-asset" className="w-full max-md:h-11" aria-required="true" {...bad("assetId")}>
              <SelectValue placeholder={`Pilih ${kindName}`} />
            </SelectTrigger>
            {/* A portrait row is taller than the trigger and would cover it. */}
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {choices.map((a) => (
                  <SelectItem key={a.assetId} value={String(a.assetId)}>
                    {/* The name beside the portrait says who it is. */}
                    {kind === "character" ? <Thumbnail src={a.previewUrl} alt="" fallback={<UserRoundIcon aria-hidden="true" />} /> : null}
                    <span className="self-center">{a.name}</span>
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          {choices.length === 0 ? <FieldDescription>Belum ada {kindName} milik Agency yang bisa dipilih.</FieldDescription> : null}
          {message("assetId")}
          {kind === "voice" && chosen ? (
            chosen.previewUrl ? (
              <audio key={chosen.assetId} controls preload="none" aria-label={`Pratinjau ${chosen.name}`} src={chosen.previewUrl} className="w-full" />
            ) : (
              <FieldDescription>Voice ini belum punya contoh suara.</FieldDescription>
            )
          ) : null}
        </Field>
        <Field data-invalid={errors.scope ? true : undefined}>
          <FieldLabel htmlFor="grant-scope" required>
            Lingkup izin
          </FieldLabel>
          <Textarea
            id="grant-scope"
            name="scope"
            maxLength={300}
            aria-required="true"
            aria-invalid={errors.scope ? true : undefined}
            aria-describedby={errors.scope ? "grant-scope-hint grant-scope-error" : "grant-scope-hint"}
          />
          <FieldDescription id="grant-scope-hint">Apa yang boleh dilakukan Brand, misalnya kampanye skincare di media sosial.</FieldDescription>
          {message("scope")}
        </Field>
        <Field data-invalid={errors.validFrom ? true : undefined}>
          <FieldLabel htmlFor="grant-from" required>
            Berlaku mulai
          </FieldLabel>
          <Input id="grant-from" name="validFrom" type="datetime-local" aria-required="true" className="max-md:h-11" {...bad("validFrom")} />
          {message("validFrom")}
        </Field>
        <Field data-invalid={errors.validUntil ? true : undefined}>
          <FieldLabel htmlFor="grant-until" required>
            Berlaku sampai
          </FieldLabel>
          <Input id="grant-until" name="validUntil" type="datetime-local" aria-required="true" className="max-md:h-11" {...bad("validUntil")} />
          {message("validUntil")}
        </Field>
      </FieldGroup>
      <Button type="submit" loading={submitting} className="max-md:h-11">
        Simpan izin pakai
      </Button>
    </fetcher.Form>
  );
}
