import { PlusIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { redirect, useFetcher, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { toast } from "@/design-system/ui/sonner";
import { errorMessage } from "@/messages";
import { accountHandle, channelLabel, invalidHandle, maxHandle, statusLabel, type PackageResult, type PublicationPackage } from "@/routes/publication-form";

export async function publicationLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [accounts, packages] = await Promise.all([
    api.GET("/brands/{brandId}/accounts", { params: { path } }),
    api.GET("/brands/{brandId}/publication-packages", { params: { path } }),
  ]);
  if (accounts.response.status === 401) throw redirect("/login");
  if (!accounts.data || !packages.data) throw new Response(null, { status: accounts.data ? packages.response.status : accounts.response.status });
  return { brand: accounts.data.brand, canManage: accounts.data.canManage, accounts: accounts.data.accounts, packages: packages.data.packages };
}

/** "Catat akun" posts here: an account recorded by hand, until the channel is connected through OAuth. */
export async function publicationAction({ params, request }: ActionFunctionArgs): Promise<PackageResult> {
  const form = await request.formData();
  const channel = (["instagram", "tiktok"] as const).find((c) => c === form.get("channel"));
  const handle = accountHandle(String(form.get("handle") ?? ""));
  if (!channel || !handle || [...handle].length > maxHandle) return { error: invalidHandle };
  const { error, response } = await api.POST("/brands/{brandId}/accounts", { params: { path: { brandId: Number(params.brandId) } }, body: { channel, handle, mode: "manual" } });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true, message: "Akun dicatat. Video Version berikutnya yang lolos Final Video QC mendapat package untuk akun ini." };
}

/** The Variant page's package tab for a package. */
const packageLink = (brandId: number, p: PublicationPackage) => `/brands/${brandId}/campaigns/${p.variant.campaignId}/storyboards/${p.variant.adId}?variant=${p.variant.id}&tab=paket`;

/** A Brand's accounts and the Publication Packages made for them. Without `canManage` no account can be recorded. */
export function PublicationPage() {
  const { brand, canManage, accounts, packages } = useLoaderData<typeof publicationLoader>();
  const channels = (["instagram", "tiktok"] as const).filter((c) => packages.some((p) => p.account.channel === c));
  return (
    <div className="flex w-full flex-col gap-10">
      <PageHeader
        back={{ to: `/brands/${brand.id}/campaigns`, label: brand.name }}
        title="Publikasi"
        description="Akun Brand per channel dan Publication Package yang dibuat untuk setiap akun setelah video lolos Final Video QC."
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

      <Section title="Akun Brand" action={canManage ? <AccountDialog /> : undefined}>
        {accounts.length === 0 ? (
          <EmptyState
            title="Belum ada akun"
            description={canManage ? "Catat akun Instagram atau TikTok Brand ini. Setiap video yang lolos Final Video QC mendapat satu package per akun." : "Account Manager mencatat akun Brand di sini."}
          />
        ) : (
          <DataList>
            {accounts.map((a) => (
              <DataListRow key={a.id} title={`@${a.handle}`} meta={channelLabel[a.channel]} trailing={<Badge variant="secondary">{a.mode === "manual" ? "Manual" : "API"}</Badge>} />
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
