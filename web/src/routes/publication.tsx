import { CalendarClockIcon, DownloadIcon, Link2Icon, PlusIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Form, redirect, redirectDocument, useFetcher, useLoaderData, useNavigation, useSearchParams, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { FoldedGroup } from "@/design-system/components/folded-group";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button, buttonVariants } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/design-system/ui/select";
import { toast } from "@/design-system/ui/sonner";
import { errorMessage, holdReason } from "@/messages";
import { AutoPublicationNote } from "@/routes/package-panel";
import { RevokeDialog } from "@/routes/revoke-dialog";
import {
  accountHandle,
  accountStatus,
  autoSkipped,
  channelLabel,
  instagramOutcome,
  intentStatusLabel,
  intentStatusNote,
  intentStatusTone,
  invalidHandle,
  localWhen,
  maxHandle,
  readiness,
  readProof,
  readSchedule,
  schedulable,
  showAttempts,
  splitSuperseded,
  statusLabel,
  timeZones,
  type BrandAccount,
  type PackageResult,
  type PublicationIntent,
  type PublicationPackage,
} from "@/routes/publication-form";

export async function publicationLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [accounts, packages, intents] = await Promise.all([
    api.GET("/brands/{brandId}/accounts", { params: { path } }),
    api.GET("/brands/{brandId}/publication-packages", { params: { path } }),
    api.GET("/brands/{brandId}/publication-intents", { params: { path } }),
  ]);
  if (accounts.response.status === 401) throw redirect("/login");
  if (!accounts.data || !packages.data || !intents.data) throw new Response(null, { status: [accounts, packages, intents].find((r) => !r.data)!.response.status });
  return {
    brand: accounts.data.brand,
    canManage: accounts.data.canManage,
    canConnect: accounts.data.canConnect,
    canSchedule: intents.data.canSchedule,
    autoPublication: intents.data.autoPublication,
    accounts: accounts.data.accounts,
    packages: packages.data.packages,
    intents: intents.data.intents,
  };
}

/**
 * The form's `intent` says which request this is: "connect" (Hubungkan Instagram: leaves for Instagram's login), "renew" or
 * "revoke" (an account's token), "schedule", "retry", "proof" or "takedown" (a Publication Intent), or none, "Catat akun": an account
 * recorded by hand.
 */
export async function publicationAction({ params, request }: ActionFunctionArgs): Promise<PackageResult> {
  const form = await request.formData();
  const brandId = Number(params.brandId);
  const intent = form.get("intent");
  if (intent === "connect") {
    const { data, error, response } = await api.POST("/brands/{brandId}/instagram-connections", { params: { path: { brandId } } });
    if (response.status === 401) throw redirect("/login");
    if (!data) return { error: errorMessage(error?.error) };
    throw redirectDocument(data.authorizationUrl); // another origin, or the fake's: a full navigation, never a client route
  }
  if (intent === "schedule") {
    const schedule = readSchedule(form);
    if ("error" in schedule) return schedule;
    const { error, response } = await api.POST("/brands/{brandId}/publication-packages/{packageId}/intents", {
      params: { path: { brandId, packageId: schedule.packageId } },
      body: { localTime: schedule.localTime, timeZone: schedule.timeZone },
    });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true, message: "Publikasi dijadwalkan. Studio memeriksa ulang hak dan klaim tepat sebelum mengirim." };
  }
  if (intent === "proof") {
    const proof = readProof(form);
    if ("error" in proof) return proof;
    const { error, response } = await api.POST("/brands/{brandId}/publication-intents/{intentId}/upload-proofs", { params: { path: { brandId, intentId: Number(form.get("id")) } }, body: proof });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true, message: "Bukti unggah dicatat. Postingan ini sekarang tercatat tayang." };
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
  if (intent === "renew" || intent === "revoke") {
    const path = { brandId, accountId: Number(form.get("accountId")) };
    const { error, response } =
      intent === "renew"
        ? await api.POST("/brands/{brandId}/accounts/{accountId}/connection/renewals", { params: { path } })
        : await api.DELETE("/brands/{brandId}/accounts/{accountId}/connection", { params: { path } });
    if (response.status === 401) throw redirect("/login");
    if (error) return { error: errorMessage(error.error) };
    return { ok: true, message: intent === "renew" ? "Token diperbarui." : "Akses dicabut. Akun kembali manual." };
  }
  const channel = (["instagram", "tiktok"] as const).find((c) => c === form.get("channel"));
  const handle = accountHandle(String(form.get("handle") ?? ""));
  if (!channel || !handle || [...handle].length > maxHandle) return { error: invalidHandle };
  const { error, response } = await api.POST("/brands/{brandId}/accounts", { params: { path: { brandId } }, body: { channel, handle, mode: "manual" } });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true, message: "Akun dicatat. Video Version berikutnya yang lolos Final Video QC mendapat package untuk akun ini." };
}

/** The Variant page's package tab for a package. */
const packageLink = (brandId: number, p: PublicationPackage) => `/brands/${brandId}/campaigns/${p.variant.campaignId}/storyboards/${p.variant.adId}?variant=${p.variant.id}&tab=paket`;

/** A Brand's accounts and the Publication Packages made for them. Without `canManage` no account can be recorded. */
export function PublicationPage() {
  const { brand, canManage, canConnect, canSchedule, autoPublication, accounts, packages, intents } = useLoaderData<typeof publicationLoader>();
  const [search] = useSearchParams();
  const outcome = instagramOutcome[search.get("instagram") ?? ""];
  const connected = outcome && !outcome.error ? outcome.text : undefined;
  useEffect(() => {
    if (connected) toast(connected); // a one-line confirmation is a toast; a refusal stays inline
  }, [connected]);
  const skipped = autoPublication ? autoSkipped(packages, intents, accounts) : [];
  const { current, previous } = splitSuperseded(packages);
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
          canManage || canConnect ? (
            <div className="flex flex-wrap gap-2">
              {canConnect ? <ConnectButton /> : null}
              {canManage ? <AccountDialog /> : null}
            </div>
          ) : undefined
        }
      >
        {outcome?.error ? (
          <Alert variant="destructive" role="alert">
            <AlertDescription>{outcome.text}</AlertDescription>
          </Alert>
        ) : null}
        {accounts.length > 0 ? <p className="text-meta text-muted-foreground">{readiness(accounts)}.</p> : null}
        {accounts.length === 0 ? (
          <EmptyState
            title="Belum ada akun"
            description={
              canManage || canConnect
                ? "Hubungkan akun Instagram Brand ini lewat login resmi Instagram, atau catat akun Instagram atau TikTok secara manual. Setiap video yang lolos Final Video QC mendapat satu package per akun."
                : "Account Manager atau Publisher menghubungkan akun Brand di sini."
            }
          />
        ) : (
          <DataList>
            {accounts.map((a) => (
              <AccountRow key={a.id} account={a} canConnect={canConnect} />
            ))}
          </DataList>
        )}
      </Section>

      <Section title="Jadwal publikasi" action={canSchedule ? <ScheduleDialog packages={schedulable(packages, intents)} /> : undefined}>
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
                      {channelLabel[account.channel]} @{account.handle}, versi {pack.version}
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
              <ChannelPackages key={channel} brandId={brand.id} channel={channel} packages={current.filter((p) => p.account.channel === channel)} />
            ))}
            {previous.length > 0 ? (
              <FoldedGroup title={`Versi sebelumnya (${previous.length})`}>
                <DataList>
                  {previous.map((p) => (
                    <PackageRow key={p.id} brandId={brand.id} pack={p} withChannel />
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
  const note = intentStatusNote[intent.status];
  return (
    <DataListRow
      title={intent.variant.coreMessage}
      meta={
        <>
          <span className="block">
            {channelLabel[intent.account.channel]} @{intent.account.handle}, versi {intent.version}, {localWhen(intent)}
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
          <StatusBadge tone={intentStatusTone[intent.status]}>{intentStatusLabel[intent.status]}</StatusBadge>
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
  const error = result && "error" in result ? result.error : undefined;
  const done = result && "ok" in result ? result : undefined;
  useEffect(() => {
    if (done) onDone(done.message);
  }, [done, onDone]);
  const invalid = error ? { "aria-invalid": true, "aria-describedby": "proof-error" } : {};
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="proof" />
      <input type="hidden" name="id" value={id} />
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

/** A button that opens the form scheduling one approved package at a local time. */
function ScheduleDialog({ packages }: { packages: PublicationPackage[] }) {
  const [open, setOpen] = useState(false);
  const onDone = useCallback((message: string) => {
    setOpen(false);
    toast(message);
  }, []);
  return (
    // Stays mounted without a trigger once nothing is left to schedule, so the form that just succeeded can confirm and close.
    <Dialog open={open} onOpenChange={setOpen}>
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
        <ScheduleForm packages={packages} onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and an empty form.
function ScheduleForm({ packages, onDone }: { packages: PublicationPackage[]; onDone: (message: string) => void }) {
  const fetcher = useFetcher<PackageResult>();
  const submitting = fetcher.state !== "idle";
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const error = result && "error" in result ? result.error : undefined;
  const done = result && "ok" in result ? result : undefined;
  useEffect(() => {
    if (done) onDone(done.message);
  }, [done, onDone]);
  const options = packages.map((p) => ({ value: String(p.id), label: `${p.variant.coreMessage}, @${p.account.handle}, versi ${p.version}` }));
  const invalid = error ? { "aria-invalid": true, "aria-describedby": "schedule-error" } : {};
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="schedule" />
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="schedule-package">Package</FieldLabel>
          <Select name="packageId" items={options} defaultValue={options[0]?.value}>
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
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="schedule-time">Tanggal dan jam</FieldLabel>
          <Input id="schedule-time" name="localTime" type="datetime-local" className="max-md:h-11" {...invalid} />
          {error ? <FieldError id="schedule-error">{error}</FieldError> : null}
        </Field>
        <Field>
          <FieldLabel htmlFor="schedule-zone">Zona waktu</FieldLabel>
          <Select name="timeZone" items={timeZones} defaultValue="Asia/Jakarta">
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
          Jadwalkan
        </Button>
      </div>
    </fetcher.Form>
  );
}

function ChannelPackages({ brandId, channel, packages }: { brandId: number; channel: string; packages: PublicationPackage[] }) {
  return (
    <section aria-label={`Package ${channelLabel[channel]}`} className="flex flex-col gap-2">
      <h3 className="text-sm font-medium text-muted-foreground">{channelLabel[channel]}</h3>
      <DataList>
        {packages.map((p) => (
          <PackageRow key={p.id} brandId={brandId} pack={p} />
        ))}
      </DataList>
    </section>
  );
}

function PackageRow({ brandId, pack: p, withChannel }: { brandId: number; pack: PublicationPackage; withChannel?: boolean }) {
  return (
    <DataListRow
      to={packageLink(brandId, p)}
      title={p.variant.coreMessage}
      meta={`${p.variant.campaignName}, Variant ${p.variant.position}, Video Version ${p.videoVersionNumber}, ${withChannel ? `${channelLabel[p.account.channel]} ` : ""}@${p.account.handle}`}
      trailing={<StatusBadge tone={p.status === "submitted" ? "pass" : "waiting"}>{`${statusLabel[p.status]}, versi ${p.version}`}</StatusBadge>}
    />
  );
}

/** Leaves for Instagram's own login; Instagram sends the person back to this page with the outcome in the address. */
function ConnectButton() {
  const navigation = useNavigation();
  return (
    <Form method="post">
      <input type="hidden" name="intent" value="connect" />
      <Button type="submit" variant="outline" loading={navigation.state !== "idle" && navigation.formData?.get("intent") === "connect"} className="max-md:h-11">
        <Link2Icon data-icon="inline-start" />
        Hubungkan Instagram
      </Button>
    </Form>
  );
}

/** One account with its status and, for a connected one, the token's expiry and the people's actions: renew and revoke. */
function AccountRow({ account, canConnect }: { account: BrandAccount; canConnect: boolean }) {
  const status = accountStatus(account);
  const fetcher = useFetcher<PackageResult>();
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const error = result && "error" in result ? result.error : undefined;
  const done = result && "ok" in result ? result.message : undefined;
  useEffect(() => {
    if (done) toast(done);
  }, [done]);
  return (
    <DataListRow
      title={`@${account.handle}`}
      meta={
        <>
          {channelLabel[account.channel]}
          {status.note ? <span className="block">{status.note}</span> : null}
          {error ? (
            <span role="alert" className="block text-destructive">
              {error}
            </span>
          ) : null}
        </>
      }
      trailing={
        <>
          <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
          {canConnect && account.mode === "api" ? (
            <>
              <fetcher.Form method="post">
                <input type="hidden" name="intent" value="renew" />
                <input type="hidden" name="accountId" value={account.id} />
                <Button type="submit" variant="outline" size="sm" loading={fetcher.state !== "idle"} aria-label={`Perbarui token @${account.handle}`} className="max-md:h-11">
                  Perbarui
                </Button>
              </fetcher.Form>
              <RevokeDialog
                title="Cabut akses akun"
                description={`Token @${account.handle} dihapus dari Studio dan akun kembali manual: video tidak lagi dikirim lewat API sampai akun dihubungkan lagi. Untuk mengakhiri izin di Instagram juga, hapus aplikasi ini di pengaturan Instagram.`}
                confirmLabel="Cabut akses"
                hidden={{ intent: "revoke", accountId: String(account.id) }}
                trigger={
                  <Button variant="destructive" size="sm" aria-label={`Cabut akses @${account.handle}`} className="max-md:h-11">
                    Cabut
                  </Button>
                }
              />
            </>
          ) : null}
        </>
      }
    />
  );
}

/** A button that opens the form recording an account of the Brand. */
function AccountDialog() {
  const [open, setOpen] = useState(false);
  const onDone = useCallback((message: string) => {
    setOpen(false);
    toast(message);
  }, []);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button className="max-md:h-11">
            <PlusIcon data-icon="inline-start" />
            Catat akun
          </Button>
        }
      />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Catat akun Brand</DialogTitle>
          <DialogDescription>Akun dicatat manual: video diunggah sendiri ke channel, lalu statusnya dicatat di Studio.</DialogDescription>
        </DialogHeader>
        <AccountForm onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher and an empty form.
function AccountForm({ onDone }: { onDone: (message: string) => void }) {
  const fetcher = useFetcher<PackageResult>();
  const submitting = fetcher.state !== "idle";
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const error = result && "error" in result ? result.error : undefined;
  const done = result && "ok" in result ? result : undefined;
  useEffect(() => {
    if (done) onDone(done.message);
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <FieldGroup>
        <FieldSet>
          <FieldLegend variant="label">Channel</FieldLegend>
          <RadioGroup name="channel" defaultValue="instagram" aria-label="Channel">
            {Object.entries(channelLabel).map(([value, label]) => (
              <Field key={value} orientation="horizontal">
                <RadioGroupItem id={`account-channel-${value}`} value={value} />
                <FieldLabel htmlFor={`account-channel-${value}`} className="font-normal">
                  {label}
                </FieldLabel>
              </Field>
            ))}
          </RadioGroup>
        </FieldSet>
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="account-handle">Nama akun</FieldLabel>
          <Input
            id="account-handle"
            name="handle"
            autoComplete="off"
            placeholder="lumbung.oat"
            autoFocus
            className="max-md:h-11"
            {...(error ? { "aria-invalid": true, "aria-describedby": "account-handle-error" } : {})}
          />
          {error ? <FieldError id="account-handle-error">{error}</FieldError> : null}
        </Field>
      </FieldGroup>
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
        <Button type="submit" loading={submitting} className="max-md:h-11">
          Catat akun
        </Button>
      </div>
    </fetcher.Form>
  );
}
