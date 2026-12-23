import { CalendarClockIcon, DownloadIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Link, redirect, useFetcher, useLoaderData, useLocation, useSearchParams, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { FoldedGroup } from "@/design-system/components/folded-group";
import { PageHeader } from "@/design-system/components/page-header";
import { PublicationStatusBadge } from "@/design-system/components/publication-status-badge";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button, buttonVariants } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { toast } from "@/design-system/ui/sonner";
import { useIsReadOnly } from "@/lib/brand-roles";
import { errorMessage, refusal, holdReason } from "@/messages";
import { AutoPublicationNote } from "@/routes/package-panel";
import { UnselectedNotice, useUnselected } from "@/routes/mandate-selection";
import {
  accountName,
  autoSkipped,
  channelLabel,
  intentStatusNote,
  localWhen,
  readiness,
  readProof,
  readSchedule,
  readTime,
  schedulable,
  showAttempts,
  splitSuperseded,
  timeZones,
  type PackageResult,
  type PublicationIntent,
  type PublicationPackage,
} from "@/routes/publication-form";
import { RevokeDialog } from "@/routes/revoke-dialog";

export async function publicationLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [accounts, packages, intents, mandate] = await Promise.all([
    api.GET("/brands/{brandId}/accounts", { params: { path } }),
    api.GET("/brands/{brandId}/publication-packages", { params: { path } }),
    api.GET("/brands/{brandId}/publication-intents", { params: { path } }),
    api.GET("/brands/{brandId}/mandate", { params: { path } }),
  ]);
  if (accounts.response.status === 401) throw redirect("/login");
  if (!accounts.data || !packages.data || !intents.data) throw new Response(null, { status: [accounts, packages, intents].find((r) => !r.data)!.response.status });
  return {
    brand: accounts.data.brand,
    canSchedule: intents.data.canSchedule,
    autoPublication: intents.data.autoPublication,
    accounts: accounts.data.accounts,
    packages: packages.data.packages,
    intents: intents.data.intents,
    mandate: mandate.data,
  };
}

/**
 * The form's `intent` says which request this is: "schedule", "reschedule", "cancel", "retry", "proof" or "takedown" (a Publication
 * Intent). The accounts are managed on the Brand settings page.
 */
export async function publicationAction({ params, request }: ActionFunctionArgs): Promise<PackageResult> {
  const form = await request.formData();
  const brandId = Number(params.brandId);
  const intent = form.get("intent");
  if (intent === "schedule") {
    const schedule = readSchedule(form);
    if ("error" in schedule) return { ...schedule, field: "localTime" };
    const { error, response } = await api.POST("/brands/{brandId}/publication-packages/{packageId}/intents", {
      params: { path: { brandId, packageId: schedule.packageId } },
      body: { localTime: schedule.localTime, timeZone: schedule.timeZone },
    });
    if (response.status === 401) throw redirect("/login");
    return error ? refusal(error.error, "localTime") : { ok: true, message: "Publikasi dijadwalkan. Studio memeriksa ulang hak dan klaim tepat sebelum mengirim." };
  }
  if (intent === "reschedule") {
    const time = readTime(form);
    if ("error" in time) return { ...time, field: "localTime" };
    const { error, response } = await api.PUT("/brands/{brandId}/publication-intents/{intentId}/schedule", { params: { path: { brandId, intentId: Number(form.get("id")) } }, body: time });
    if (response.status === 401) throw redirect("/login");
    return error ? refusal(error.error, "localTime") : { ok: true, message: "Jadwal diubah." };
  }
  if (intent === "cancel") {
    const { error, response } = await api.POST("/brands/{brandId}/publication-intents/{intentId}/cancellations", { params: { path: { brandId, intentId: Number(form.get("id")) } } });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true, message: "Jadwal dibatalkan." };
  }
  if (intent === "proof") {
    const proof = readProof(form);
    if ("error" in proof) return { ...proof, field: "postLink" };
    const { error, response } = await api.POST("/brands/{brandId}/publication-intents/{intentId}/upload-proofs", { params: { path: { brandId, intentId: Number(form.get("id")) } }, body: proof });
    if (response.status === 401) throw redirect("/login");
    return error ? refusal(error.error, "postLink") : { ok: true, message: "Bukti unggah dicatat. Postingan ini sekarang tercatat tayang." };
  }
  if (intent === "retry" || intent === "takedown") {
    const { error, response } =
      intent === "retry"
        ? await api.POST("/brands/{brandId}/publication-intents/{intentId}/retries", { params: { path: { brandId, intentId: Number(form.get("id")) } } })
        : await api.POST("/brands/{brandId}/takedown-tasks/{taskId}/completions", { params: { path: { brandId, taskId: Number(form.get("id")) } } });
    if (response.status === 401) throw redirect("/login");
    if (error) return { error: errorMessage(error.error) };
    return { ok: true, message: intent === "retry" ? "Permintaan coba ulang dikirim. Studio mencocokkan hasil sebelumnya dengan Instagram lebih dulu." : "Postingan ditandai sudah diturunkan." };
  }
  return { error: errorMessage(undefined) };
}

/** The Variant page's package tab for a package. */
const packageLink = (brandId: number, p: PublicationPackage) => `/brands/${brandId}/campaigns/${p.variant.campaignId}/storyboards/${p.variant.adId}?variant=${p.variant.id}&tab=paket`;

/** A Brand's accounts at a glance and the Publication Packages made for them; the accounts themselves are managed in the Brand settings. */
export function PublicationPage() {
  const { brand, canSchedule, autoPublication, accounts, packages, intents, mandate } = useLoaderData<typeof publicationLoader>();
  const unselected = useUnselected(brand.id, "publisher", mandate) && !canSchedule; // an Account Manager who is also a Publisher may schedule
  const readOnly = useIsReadOnly(brand.id);
  const skipped = autoPublication && !readOnly ? autoSkipped(packages, intents, accounts) : [];
  const { current, previous } = splitSuperseded(packages);
  // The router does not scroll to the #intent-<id> of a Dashboard link.
  const { hash } = useLocation();
  useEffect(() => {
    if (hash) document.getElementById(hash.slice(1))?.scrollIntoView();
  }, [hash]);
  const waiting = canSchedule ? schedulable(packages, intents) : [];
  // A Dashboard link names the package to schedule (?jadwalkan=<id>): the form opens on it, unless it no longer waits.
  // The bell can name another package while this page is open: the form opens then too.
  const link = useSearchParams()[0].get("jadwalkan");
  const asked = waiting.find((p) => String(p.id) === link)?.id;
  const [scheduling, setScheduling] = useState({ open: asked !== undefined, packageId: asked, link });
  if (scheduling.link !== link) setScheduling({ open: asked !== undefined, packageId: asked, link });
  const onScheduleOpen = useCallback((open: boolean) => setScheduling((s) => ({ ...s, open, packageId: open ? undefined : s.packageId })), []);
  const scheduleFrom = (p: PublicationPackage) => (waiting.includes(p) ? () => setScheduling({ open: true, packageId: p.id, link }) : undefined);
  const channels = (["instagram", "tiktok"] as const).filter((c) => packages.some((p) => p.account.channel === c));
  return (
    <div className="flex w-full flex-col gap-10">
      <PageHeader
        back={{ to: `/brands/${brand.id}/campaigns`, label: brand.name }}
        title="Publikasi"
        description="Akun media sosial Brand per channel dan Publication Package yang dibuat untuk setiap akun setelah video lolos Final Video QC."
      />

      {autoPublication ? <AutoPublicationNote /> : null}

      <Section
        title="Akun media sosial"
        action={
          <Link to={`/brands/${brand.id}/settings`} className={buttonVariants({ variant: "outline", className: "max-md:h-11" })}>
            Kelola di Pengaturan Brand
          </Link>
        }
      >
        {accounts.length > 0 ? (
          <p className="text-meta text-muted-foreground">{readiness(accounts)}.</p>
        ) : (
          <EmptyState
            title="Belum ada akun"
            description="Hubungkan atau catat akun Instagram dan TikTok Brand ini di Pengaturan Brand. Setiap video yang lolos Final Video QC mendapat satu package per akun."
          />
        )}
      </Section>

      <Section title="Jadwal publikasi" action={canSchedule ? <ScheduleDialog packages={waiting} packageId={scheduling.packageId} open={scheduling.open} onOpenChange={onScheduleOpen} /> : undefined}>
        {unselected && mandate ? <UnselectedNotice role="publisher" accountManagers={mandate.accountManagers} /> : null}
        {intents.length === 0 ? (
          <EmptyState
            title="Belum ada jadwal"
            description={
              canSchedule
                ? "Package yang sudah disetujui di akun Instagram yang tersambung lewat API, atau di akun TikTok manual, bisa dijadwalkan di sini. Hak dan klaim diperiksa ulang tepat sebelum dikirim atau disiapkan untuk diunggah."
                : "Account Manager atau Publisher menjadwalkan package yang sudah disetujui."
            }
          />
        ) : (
          <DataList>
            {intents.map((i) => (
              <IntentRow key={i.id} brandId={brand.id} intent={i} canSchedule={canSchedule} />
            ))}
          </DataList>
        )}
      </Section>

      {skipped.length > 0 ? (
        <Section title="Dilewati Auto Publication">
          <DataList>
            {skipped.map(({ pack, account, todo }) => (
              <DataListRow
                key={pack.id}
                title={pack.variant.coreMessage}
                meta={
                  <>
                    <span className="block">
                      {accountName(account)}, versi {pack.version}
                    </span>
                    <span className="block">{todo}</span>
                  </>
                }
                trailing={<StatusBadge tone="waiting">Tidak dikirim otomatis</StatusBadge>}
              />
            ))}
          </DataList>
        </Section>
      ) : null}

      <Section title="Publication Package">
        {packages.length === 0 ? (
          <EmptyState title="Belum ada Publication Package" description="Package dibuat di tahap terakhir produksi Variant, untuk setiap akun yang tercatat di Brand ini." />
        ) : (
          <>
            {channels.map((channel) => (
              <ChannelPackages key={channel} brandId={brand.id} channel={channel} packages={current.filter((p) => p.account.channel === channel)} scheduleFrom={scheduleFrom} />
            ))}
            {previous.length > 0 ? (
              <FoldedGroup title={`Versi sebelumnya (${previous.length})`}>
                <DataList>
                  {previous.map((p) => (
                    <PackageRow key={p.id} brandId={brand.id} pack={p} onSchedule={scheduleFrom(p)} withChannel />
                  ))}
                </DataList>
              </FoldedGroup>
            ) : null}
          </>
        )}
      </Section>
    </div>
  );
}

const takedownReasons = (reasons: string[]) => reasons.map(holdReason).join(", ");

/** One Publication Intent: when it goes out, where it stands, why it was held, and what a person must do next. */
function IntentRow({ brandId, intent, canSchedule }: { brandId: number; intent: PublicationIntent; canSchedule: boolean }) {
  const fetcher = useFetcher<PackageResult>();
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const error = result && "error" in result ? result.error : undefined;
  const done = result && "ok" in result ? result.message : undefined;
  useEffect(() => {
    if (done) toast(done);
  }, [done]);
  const note = useIsReadOnly(brandId) ? undefined : intentStatusNote[intent.status]; // what staff do next
  return (
    <DataListRow
      id={`intent-${intent.id}`}
      title={intent.variant.coreMessage}
      meta={
        <>
          <span className="block">
            {accountName(intent.account)}, versi {intent.version}, {localWhen(intent)}
          </span>
          {intent.automatic ? <span className="block">Dijadwalkan otomatis oleh Auto Publication, tanpa Publisher.</span> : null}
          {note ? <span className="block">{note}</span> : null}
          {intent.manualProof ? (
            <span className="block">
              Bukti unggah manual: {intent.manualProof.postLink}, diposting {manualWhen(intent.manualProof.postedAt)}.
            </span>
          ) : null}
          {intent.holds.length > 0 ? (
            <span className="block font-medium text-foreground">Publication Hold: {intent.holds.map((h) => holdReason(h.reason)).join(", ")}.</span>
          ) : null}
          {showAttempts(intent) ? <span className="block">Percobaan kirim: {intent.attempts.length}</span> : null}
          {intent.takedownTasks.map((t) => (
            <TakedownTask key={t.id} task={t} channel={channelLabel[intent.account.channel] ?? intent.account.channel} canSchedule={canSchedule} />
          ))}
          {error ? (
            <span role="alert" className="block text-destructive">
              {error}
            </span>
          ) : null}
        </>
      }
      trailing={
        <>
          <PublicationStatusBadge status={intent.publicationStatus} />
          {intent.status === "published" ? (
            <Link to={`/brands/${brandId}/posts/${intent.id}`} className={buttonVariants({ variant: "outline", size: "sm", className: "max-md:h-11" })}>
              Lihat postingan
            </Link>
          ) : null}
          {canSchedule && intent.status === "upload_ready" ? (
            <>
              <a
                href={`/api/v1/brands/${brandId}/publication-intents/${intent.id}/upload-package`}
                download
                aria-label={`Unduh paket ${intent.variant.coreMessage}`}
                className={buttonVariants({ variant: "outline", size: "sm", className: "max-md:h-11" })}
              >
                <DownloadIcon data-icon="inline-start" />
                Unduh paket
              </a>
              <ProofDialog intent={intent} />
            </>
          ) : null}
          {canSchedule ? <ChangeSchedule intent={intent} /> : null}
          {canSchedule && (intent.status === "uncertain" || intent.status === "failed") ? (
            <fetcher.Form method="post">
              <input type="hidden" name="intent" value="retry" />
              <input type="hidden" name="id" value={intent.id} />
              <Button type="submit" variant="outline" size="sm" loading={fetcher.state !== "idle"} aria-label={`Coba ulang ${intent.variant.coreMessage}`} className="max-md:h-11">
                Coba ulang
              </Button>
            </fetcher.Form>
          ) : null}
        </>
      }
    />
  );
}

/** Moves or cancels a schedule. Both dialogs stay mounted once the post is on its way, so a refusal that came too late can be read. */
function ChangeSchedule({ intent }: { intent: PublicationIntent }) {
  const [open, setOpen] = useState(false);
  const onDone = useCallback((message: string) => {
    setOpen(false);
    toast(message);
  }, []);
  const what = `${accountName(intent.account)}, ${intent.variant.coreMessage}`;
  const scheduled = intent.status === "scheduled";
  return (
    <>
      <Dialog open={open} onOpenChange={setOpen}>
        {scheduled ? (
          <DialogTrigger
            render={
              <Button variant="outline" size="sm" aria-label={`Ubah jadwal ${what}`} className="max-md:h-11">
                Ubah jadwal
              </Button>
            }
          />
        ) : null}
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Ubah jadwal</DialogTitle>
            <DialogDescription>
              {what}. Hak dan klaim diperiksa ulang tepat sebelum dikirim.
            </DialogDescription>
          </DialogHeader>
          <ScheduleForm intent={intent} onDone={onDone} />
        </DialogContent>
      </Dialog>
      <RevokeDialog
        title="Batalkan jadwal?"
        description={`${what}, ${localWhen(intent)}. Postingan ini tidak akan dikirim. Paket postingnya bisa Anda jadwalkan lagi.${intent.status === "upload_ready" ? " Jika Anda sudah mengunggahnya, jangan batalkan: catat bukti unggahnya." : ""}`}
        confirmLabel="Batalkan jadwal"
        cancelLabel="Kembali"
        hidden={{ intent: "cancel", id: String(intent.id) }}
        trigger={
          scheduled || intent.status === "upload_ready" ? (
            <Button variant="ghost" size="sm" aria-label={`Batalkan jadwal ${what}`} className="max-md:h-11">
              Batalkan
            </Button>
          ) : undefined
        }
      />
    </>
  );
}

const manualFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
const manualWhen = (iso: string) => manualFormat.format(new Date(iso));

/** A button that opens the form recording the proof that an upload-ready package was posted by hand. */
function ProofDialog({ intent }: { intent: PublicationIntent }) {
  const [open, setOpen] = useState(false);
  // No toast: the intent is published as soon as the proof is saved, so this dialog unmounts with its row's buttons; the row says it.
  const onDone = useCallback(() => setOpen(false), []);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button size="sm" aria-label={`Catat bukti unggah ${intent.variant.coreMessage}`} className="max-md:h-11">
            Catat bukti unggah
          </Button>
        }
      />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Catat bukti unggah</DialogTitle>
          <DialogDescription>Isi tautan postingan TikTok dan waktu Anda memostingnya. Postingan baru tercatat tayang setelah bukti ini disimpan.</DialogDescription>
        </DialogHeader>
        <ProofForm id={intent.id} onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and an empty form.
function ProofForm({ id, onDone }: { id: number; onDone: (message: string) => void }) {
  const fetcher = useFetcher<PackageResult>();
  const submitting = fetcher.state !== "idle";
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const failure = result && "error" in result ? result : undefined;
  const error = failure?.field ? failure.error : undefined;
  const formError = failure?.field ? undefined : failure?.error;
  const done = result && "ok" in result ? result : undefined;
  useEffect(() => {
    if (done) onDone(done.message);
  }, [done, onDone]);
  const invalid = error ? { "aria-invalid": true, "aria-describedby": "proof-error" } : {};
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="proof" />
      <input type="hidden" name="id" value={id} />
      {formError ? (
        <Alert variant="destructive">
          <AlertDescription>{formError}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="proof-link">Tautan postingan</FieldLabel>
          <Input id="proof-link" name="postLink" type="url" autoComplete="off" placeholder="https://www.tiktok.com/@merek/video/..." className="max-md:h-11" {...invalid} />
        </Field>
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="proof-time">Waktu posting</FieldLabel>
          <Input id="proof-time" name="postedAt" type="datetime-local" className="max-md:h-11" {...invalid} />
          {error ? <FieldError id="proof-error">{error}</FieldError> : null}
        </Field>
      </FieldGroup>
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" loading={submitting} className="max-md:h-11">
          Catat bukti
        </Button>
      </div>
    </fetcher.Form>
  );
}

/** Live material that lost its rights or claims. The platform never deletes a post: a person takes it down and marks the task done. */
function TakedownTask({ task, channel, canSchedule }: { task: PublicationIntent["takedownTasks"][number]; channel: string; canSchedule: boolean }) {
  const fetcher = useFetcher<PackageResult>();
  const error = fetcher.state === "idle" && fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  return (
    <span className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg border border-destructive/40 px-3 py-2">
      <span className="min-w-0 flex-1 basis-60">
        <span className="block font-medium text-foreground">Takedown Task {task.status === "done" ? "selesai" : "terbuka"}</span>
        <span className="block">
          {task.status === "done"
            ? "Postingan sudah diturunkan oleh seorang rekan."
            : `${task.externalPostId ? "Postingan masih tayang" : "Postingan mungkin sudah tayang (hasil kirim belum pasti)"}, tetapi ${takedownReasons(task.reasons).toLowerCase()}. Studio tidak menghapus postingan: turunkan sendiri di ${channel}, lalu tandai selesai.`}
        </span>
        {error ? (
          <span role="alert" className="block text-destructive">
            {error}
          </span>
        ) : null}
      </span>
      {canSchedule && task.status === "open" ? (
        <fetcher.Form method="post">
          <input type="hidden" name="intent" value="takedown" />
          <input type="hidden" name="id" value={task.id} />
          <Button type="submit" variant="outline" size="sm" loading={fetcher.state !== "idle"} className="max-md:h-11">
            Tandai sudah diturunkan
          </Button>
        </fetcher.Form>
      ) : null}
    </span>
  );
}

type ScheduleDialogProps = { packages: PublicationPackage[]; packageId?: number; open: boolean; onOpenChange: (open: boolean) => void };

/** A button that opens the form scheduling one approved package at a local time. A package's own row opens it on that package (packageId). */
function ScheduleDialog({ packages, packageId, open, onOpenChange }: ScheduleDialogProps) {
  const onDone = useCallback(
    (message: string) => {
      onOpenChange(false);
      toast(message);
    },
    [onOpenChange],
  );
  return (
    // Stays mounted without a trigger once nothing is left to schedule, so the form that just succeeded can confirm and close.
    <Dialog open={open} onOpenChange={onOpenChange}>
      {packages.length > 0 ? (
        <DialogTrigger
          render={
            <Button className="max-md:h-11">
              <CalendarClockIcon data-icon="inline-start" />
              Jadwalkan
            </Button>
          }
        />
      ) : null}
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Jadwalkan publikasi</DialogTitle>
          <DialogDescription>Pilih package yang sudah disetujui dan waktu setempat. Hak dan klaim diperiksa ulang tepat sebelum dikirim; jika gagal, publikasi ditahan.</DialogDescription>
        </DialogHeader>
        <ScheduleForm packages={packages} initial={packages.find((p) => p.id === packageId)} onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

type ScheduleFormProps = { packages?: PublicationPackage[]; initial?: PublicationPackage; /** The schedule to move; its account and package stay. */ intent?: PublicationIntent; onDone: (message: string) => void };

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and an empty form.
function ScheduleForm({ packages = [], initial = packages[0], intent, onDone }: ScheduleFormProps) {
  const fetcher = useFetcher<PackageResult>();
  const submitting = fetcher.state !== "idle";
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const failure = result && "error" in result ? result : undefined;
  const error = failure?.field ? failure.error : undefined;
  const formError = failure?.field ? undefined : failure?.error;
  const done = result && "ok" in result ? result : undefined;
  useEffect(() => {
    if (done) onDone(done.message);
  }, [done, onDone]);
  const options = packages.map((p) => ({ value: String(p.id), label: `${accountName(p.account)}, ${p.variant.coreMessage}, versi ${p.version}` }));
  const chosen = timeZones.some((z) => z.value === intent?.timeZone) ? intent : undefined; // Auto Publication's time is in UTC, which the form does not offer
  const invalid = error ? { "aria-invalid": true, "aria-describedby": "schedule-error" } : {};
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value={intent ? "reschedule" : "schedule"} />
      {intent ? <input type="hidden" name="id" value={intent.id} /> : null}
      {formError ? (
        <Alert variant="destructive">
          <AlertDescription>{formError}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        {intent ? null : (
          <Field>
            <FieldLabel htmlFor="schedule-package">Package</FieldLabel>
            <Select name="packageId" items={options} defaultValue={initial && String(initial.id)}>
              <SelectTrigger id="schedule-package" className="w-full max-md:h-11">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {options.map((o) => (
                    <SelectItem key={o.value} value={o.value}>
                      {o.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
        )}
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="schedule-time">Tanggal dan jam</FieldLabel>
          <Input id="schedule-time" name="localTime" type="datetime-local" defaultValue={chosen?.localTime} className="max-md:h-11" {...invalid} />
          {error ? <FieldError id="schedule-error">{error}</FieldError> : null}
        </Field>
        <Field>
          <FieldLabel htmlFor="schedule-zone">Zona waktu</FieldLabel>
          <Select name="timeZone" items={timeZones} defaultValue={chosen?.timeZone ?? "Asia/Jakarta"}>
            <SelectTrigger id="schedule-zone" className="w-full max-md:h-11">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {timeZones.map((z) => (
                  <SelectItem key={z.value} value={z.value}>
                    {z.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </Field>
      </FieldGroup>
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" loading={submitting} className="max-md:h-11">
          {intent ? "Simpan jadwal" : "Jadwalkan"}
        </Button>
      </div>
    </fetcher.Form>
  );
}

type ChannelPackagesProps = { brandId: number; channel: string; packages: PublicationPackage[]; scheduleFrom: (p: PublicationPackage) => (() => void) | undefined };

function ChannelPackages({ brandId, channel, packages, scheduleFrom }: ChannelPackagesProps) {
  return (
    <section aria-label={`Package ${channelLabel[channel]}`} className="flex flex-col gap-2">
      <h3 className="text-sm font-medium text-muted-foreground">{channelLabel[channel]}</h3>
      <DataList>
        {packages.map((p) => (
          <PackageRow key={p.id} brandId={brandId} pack={p} onSchedule={scheduleFrom(p)} />
        ))}
      </DataList>
    </section>
  );
}

/** A package, linked to its Variant. One that waits for a schedule carries its own button, so only its title is the link. */
function PackageRow({ brandId, pack: p, withChannel, onSchedule }: { brandId: number; pack: PublicationPackage; withChannel?: boolean; onSchedule?: () => void }) {
  return (
    <DataListRow
      to={onSchedule ? undefined : packageLink(brandId, p)}
      title={
        onSchedule ? (
          <Link to={packageLink(brandId, p)} className="underline-offset-4 hover:underline">
            {p.variant.coreMessage}
          </Link>
        ) : (
          p.variant.coreMessage
        )
      }
      trailing={
        onSchedule ? (
          <Button variant="outline" size="sm" onClick={onSchedule} aria-label={`Jadwalkan ${accountName(p.account)}, ${p.variant.coreMessage}`} className="max-md:h-11">
            <CalendarClockIcon data-icon="inline-start" />
            Jadwalkan
          </Button>
        ) : undefined
      }
      meta={
        // Under the text, as on the approvals page: beside it, the longer statuses cut the title off on a phone.
        <span className="flex flex-col items-start gap-1.5">
          {`${p.variant.campaignName}, Variant ${p.variant.position}, Video Version ${p.videoVersionNumber}, ${withChannel ? `${channelLabel[p.account.channel]} ` : ""}@${p.account.handle}`}
          <PublicationStatusBadge status={p.publicationStatus} version={p.version} />
        </span>
      }
    />
  );
}
