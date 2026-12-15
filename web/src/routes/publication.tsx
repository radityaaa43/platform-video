import { Link2Icon, PlusIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Form, redirect, redirectDocument, useFetcher, useLoaderData, useNavigation, useSearchParams, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { toast } from "@/design-system/ui/sonner";
import { errorMessage } from "@/messages";
import { RevokeDialog } from "@/routes/revoke-dialog";
import { accountHandle, accountStatus, channelLabel, instagramOutcome, invalidHandle, maxHandle, statusLabel, type BrandAccount, type PackageResult, type PublicationPackage } from "@/routes/publication-form";

export async function publicationLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [accounts, packages] = await Promise.all([
    api.GET("/brands/{brandId}/accounts", { params: { path } }),
    api.GET("/brands/{brandId}/publication-packages", { params: { path } }),
  ]);
  if (accounts.response.status === 401) throw redirect("/login");
  if (!accounts.data || !packages.data) throw new Response(null, { status: accounts.data ? packages.response.status : accounts.response.status });
  return { brand: accounts.data.brand, canManage: accounts.data.canManage, canConnect: accounts.data.canConnect, accounts: accounts.data.accounts, packages: packages.data.packages };
}

/**
 * The form's `intent` says which request this is: "connect" (Hubungkan Instagram: leaves for Instagram's login), "renew" or
 * "revoke" (an account's token), or none, "Catat akun": an account recorded by hand.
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
  const { brand, canManage, canConnect, accounts, packages } = useLoaderData<typeof publicationLoader>();
  const [search] = useSearchParams();
  const outcome = instagramOutcome[search.get("instagram") ?? ""];
  const connected = outcome && !outcome.error ? outcome.text : undefined;
  useEffect(() => {
    if (connected) toast(connected); // a one-line confirmation is a toast; a refusal stays inline
  }, [connected]);
  const channels = (["instagram", "tiktok"] as const).filter((c) => packages.some((p) => p.account.channel === c));
  return (
    <div className="flex w-full flex-col gap-10">
      <PageHeader
        back={{ to: `/brands/${brand.id}/campaigns`, label: brand.name }}
        title="Publikasi"
        description="Akun media sosial Brand per channel dan Publication Package yang dibuat untuk setiap akun setelah video lolos Final Video QC."
      />

      <Section title="Publication Package">
        {packages.length === 0 ? (
          <EmptyState title="Belum ada Publication Package" description="Package dibuat di tahap terakhir produksi Variant, untuk setiap akun yang tercatat di Brand ini." />
        ) : (
          channels.map((channel) => (
            <ChannelPackages key={channel} brandId={brand.id} channel={channel} packages={packages.filter((p) => p.account.channel === channel)} />
          ))
        )}
      </Section>

      <Section
        title="Akun media sosial"
        action={
          canManage || canConnect ? (
            <div className="flex flex-wrap justify-end gap-2">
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
    </div>
  );
}

function ChannelPackages({ brandId, channel, packages }: { brandId: number; channel: string; packages: PublicationPackage[] }) {
  return (
    <section aria-label={`Package ${channelLabel[channel]}`} className="flex flex-col gap-2">
      <h3 className="text-sm font-medium text-muted-foreground">{channelLabel[channel]}</h3>
      <DataList>
        {packages.map((p) => (
          <DataListRow
            key={p.id}
            to={packageLink(brandId, p)}
            title={p.variant.coreMessage}
            meta={`${p.variant.campaignName}, Variant ${p.variant.position}, Video Version ${p.videoVersionNumber}, @${p.account.handle}`}
            trailing={<StatusBadge tone={p.status === "submitted" ? "pass" : "waiting"}>{`${statusLabel[p.status]}, versi ${p.version}`}</StatusBadge>}
          />
        ))}
      </DataList>
    </section>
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
