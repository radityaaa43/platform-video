import { RotateCwIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { useFetcher } from "react-router";

import type { components } from "@/api/schema";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { toast } from "@/design-system/ui/sonner";
import type { LimitResult } from "@/routes/generation-limit-form";

type ShotProduction = components["schemas"]["ShotProduction"];

const usd = new Intl.NumberFormat("id-ID", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 4 });

type Props = {
  /** "Shot 2, Hook": how the page names the Shot. */
  label: string;
  shot: ShotProduction;
  versionId: number;
  /** An Editor or Account Manager may regenerate. */
  canRegenerate: boolean;
  /** Only an Editor extends a stopped Shot's limit. */
  canExtend: boolean;
  /** An attempt of this Shot is still running, so another would race it. */
  inFlight: boolean;
};

/** The Generation Limit of one Shot: attempts used, Selective Regeneration with its estimate (information only), and an Editor's extension once the Shot has stopped. */
export function ShotLimit({ label, shot, versionId, canRegenerate, canExtend, inFlight }: Props) {
  const fetcher = useFetcher<LimitResult>();
  const busy = fetcher.state !== "idle";
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const stopped = shot.awaitingExtension; // a regeneration that hits the limit shows through the revalidated page
  // Two grid cells of the Shot group (see ProductionSection): the controls beside the heading, the notices under it.
  return (
    <>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-meta text-muted-foreground tabular-nums md:col-start-2 md:row-start-1 md:justify-self-end">
        <span>{`Percobaan ${shot.attempts} dari ${shot.limit}`}</span>
        {stopped ? <StatusBadge tone="waiting">Menunggu perpanjangan batas</StatusBadge> : null}
        {stopped && canExtend ? <ExtendDialog label={label} shot={shot} /> : null}
        {!stopped && canRegenerate ? (
          <>
            <span>{`Perkiraan ${usd.format(shot.regenerationMicros / 1_000_000)}`}</span>
            {shot.step === "talking" ? (
              <RegenerateTalkingDialog label={label} shot={shot} versionId={versionId} disabled={inFlight} />
            ) : (
              <Button
                variant="outline"
                size="sm"
                className="max-md:h-11"
                loading={busy}
                disabled={inFlight}
                aria-label={`Buat ulang ${label}`}
                onClick={() => void fetcher.submit({ intent: "regenerate", versionId: String(versionId), shotId: String(shot.shotId) }, { method: "post" })}
              >
                {busy ? null : <RotateCwIcon data-icon="inline-start" />}
                Buat ulang
              </Button>
            )}
          </>
        ) : null}
      </div>
      {stopped || error ? (
        <div className="flex flex-col gap-2 md:col-span-2">
          {stopped ? (
            <p role="status" className="text-meta text-muted-foreground">
              {canExtend ? "Batas generasi tercapai, jadi Shot ini berhenti. Tambah percobaan agar produksinya berlanjut." : "Batas generasi tercapai, jadi Shot ini berhenti. Editor sudah diberi tahu dan akan menambah percobaan."}
            </p>
          ) : null}
          {error ? (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          ) : null}
        </div>
      ) : null}
    </>
  );
}

// The SOP's talking settings: "Expressive" is the default, "Stable" calms gestures that came out too strong.
const expressivenessOptions = [
  { value: "high", label: "Ekspresif" },
  { value: "low", label: "Stabil, gerak lebih tenang" },
] as const;

/** The choice a talking Shot's Regenerate and limit extension send as `expressiveness`. */
function ExpressivenessField({ id }: { id: string }) {
  return (
    <FieldSet>
      <FieldLegend variant="label">Gaya gerak</FieldLegend>
      <RadioGroup name="expressiveness" defaultValue="high" aria-label="Gaya gerak">
        {expressivenessOptions.map((o) => (
          <Field key={o.value} orientation="horizontal">
            <RadioGroupItem id={`${id}-${o.value}`} value={o.value} />
            <FieldLabel htmlFor={`${id}-${o.value}`} className="font-normal">
              {o.label}
            </FieldLabel>
          </Field>
        ))}
      </RadioGroup>
    </FieldSet>
  );
}

/** Regenerate of a talking Shot: the same action, with the talking setting chosen first. */
function RegenerateTalkingDialog({ label, shot, versionId, disabled }: { label: string; shot: ShotProduction; versionId: number; disabled: boolean }) {
  const [open, setOpen] = useState(false);
  const onDone = useCallback(() => setOpen(false), []);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button variant="outline" size="sm" className="max-md:h-11" disabled={disabled} aria-label={`Buat ulang ${label}`} />}>
        <RotateCwIcon data-icon="inline-start" />
        Buat ulang
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{`Buat ulang ${label}`}</DialogTitle>
          <DialogDescription>{`Perkiraan ${usd.format(shot.regenerationMicros / 1_000_000)}`}</DialogDescription>
        </DialogHeader>
        <RegenerateTalkingForm shot={shot} versionId={versionId} onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher.
function RegenerateTalkingForm({ shot, versionId, onDone }: { shot: ShotProduction; versionId: number; onDone: () => void }) {
  const fetcher = useFetcher<LimitResult>();
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="regenerate" />
      <input type="hidden" name="versionId" value={versionId} />
      <input type="hidden" name="shotId" value={shot.shotId} />
      <FieldGroup>
        <ExpressivenessField id="regenerate-expressiveness" />
      </FieldGroup>
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" loading={fetcher.state !== "idle"} className="max-md:h-11">
          Buat ulang
        </Button>
      </div>
    </fetcher.Form>
  );
}

function ExtendDialog({ label, shot }: { label: string; shot: ShotProduction }) {
  const [open, setOpen] = useState(false);
  const onDone = useCallback(() => {
    setOpen(false);
    toast("Batas diperpanjang. Shot dilanjutkan.");
  }, []);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button size="sm" className="max-md:h-11" aria-label={`Tambah percobaan ${label}`} />}>Tambah percobaan</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{`Tambah percobaan untuk ${label}`}</DialogTitle>
          <DialogDescription>{`Batas saat ini ${shot.limit} percobaan. Perpanjangan dicatat di jejak audit dan tidak memerlukan persetujuan.`}</DialogDescription>
        </DialogHeader>
        <ExtendForm shot={shot} onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher.
function ExtendForm({ shot, onDone }: { shot: ShotProduction; onDone: () => void }) {
  const fetcher = useFetcher<LimitResult>();
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data : undefined;
  const error = failure?.field ? failure.error : undefined;
  const formError = failure?.field ? undefined : failure?.error;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="extend" />
      <input type="hidden" name="shotId" value={shot.shotId} />
      <input type="hidden" name="step" value={shot.step} />
      {formError ? (
        <Alert variant="destructive">
          <AlertDescription>{formError}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="extra-attempts">Percobaan tambahan</FieldLabel>
          <Input
            id="extra-attempts"
            name="attempts"
            type="number"
            inputMode="numeric"
            min={1}
            max={10}
            defaultValue={1}
            autoFocus
            className="max-md:h-11"
            {...(error ? { "aria-invalid": true, "aria-describedby": "extra-attempts-error" } : { "aria-describedby": "extra-attempts-hint" })}
          />
          <FieldDescription id="extra-attempts-hint">Antara 1 dan 10. Percobaan yang sedang menunggu langsung dijalankan.</FieldDescription>
          {error ? <FieldError id="extra-attempts-error">{error}</FieldError> : null}
        </Field>
        {shot.step === "talking" ? <ExpressivenessField id="extend-expressiveness" /> : null}
      </FieldGroup>
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" loading={fetcher.state !== "idle"} className="max-md:h-11">
          Tambah dan lanjutkan
        </Button>
      </div>
    </fetcher.Form>
  );
}
