import { Link2Icon, PlusIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { useFetcher, useSearchParams } from "react-router";

import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { toast } from "@/design-system/ui/sonner";
import { RevokeDialog } from "@/routes/revoke-dialog";
import { accountStatus, channelLabel, instagramOutcome, readiness, type BrandAccount, type PackageResult } from "@/routes/publication-form";

/** The Brand's social accounts: connect Instagram, record an account by hand, renew or revoke a token. The route's action does the work. */
export function AccountsSection({ accounts, canManage, canConnect }: { accounts: BrandAccount[]; canManage: boolean; canConnect: boolean }) {
  const [search] = useSearchParams();
  const outcome = instagramOutcome[search.get("instagram") ?? ""]; // Instagram sends the person back here with the result in the address
  const connected = outcome && !outcome.error ? outcome.text : undefined;
  useEffect(() => {
    if (connected) toast(connected); // a one-line confirmation is a toast; a refusal stays inline
  }, [connected]);
  return (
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
              ? "Hubungkan akun Instagram Brand ini lewat login resmi Instagram, atau catat akun Instagram atau TikTok secara manual. Setiap video yang lulus Final Video QC mendapat satu paket posting per akun."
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
  );
}

/** Leaves for Instagram's own login; Instagram sends the person back to this page with the outcome in the address. */
function ConnectButton() {
  const fetcher = useFetcher<PackageResult>();
  const error = fetcher.state === "idle" && fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  return (
    <fetcher.Form method="post">
      <input type="hidden" name="intent" value="connect" />
      <Button type="submit" variant="outline" loading={fetcher.state !== "idle"} className="max-md:h-11">
        <Link2Icon data-icon="inline-start" />
        Hubungkan Instagram
      </Button>
      {error ? (
        <span role="alert" className="mt-2 block text-sm text-destructive">
          {error}
        </span>
      ) : null}
    </fetcher.Form>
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
  const failure = result && "error" in result ? result : undefined;
  const error = failure?.field ? failure.error : undefined;
  const formError = failure?.field ? undefined : failure?.error;
  const done = result && "ok" in result ? result : undefined;
  useEffect(() => {
    if (done) onDone(done.message);
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
      <input type="hidden" name="intent" value="record" />
      {formError ? (
        <Alert variant="destructive">
          <AlertDescription>{formError}</AlertDescription>
        </Alert>
      ) : null}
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
