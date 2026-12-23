import { InfoIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { Form, Link, redirect, redirectDocument, useActionData, useLoaderData, useNavigation, useRouteLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Field, FieldContent, FieldDescription, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { toast } from "@/design-system/ui/sonner";
import { Switch } from "@/design-system/ui/switch";
import { useBrandRoles, useIsReadOnly } from "@/lib/brand-roles";
import { dateTime } from "@/lib/format";
import { UnsavedWork, useKept } from "@/lib/unsaved-work";
import { errorMessage, refusal } from "@/messages";
import type { appLoader } from "@/routes/app-layout";
import { AccountsSection } from "@/routes/brand-accounts";
import { MusicSection } from "@/routes/brand-music";
import { musicFailure, readMusic } from "@/routes/brand-music-form";
import type { FormResult } from "@/routes/library-dialog";
import { uploadBody } from "@/routes/library-upload";
import { missingSelections, MissingSelectionWarning } from "@/routes/mandate-selection";
import { PurgeBrand } from "@/routes/purge";
import { accountHandle, invalidHandle, maxHandle, publicationSummary, type PackageResult } from "@/routes/publication-form";

export async function brandSettingsLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId) };
  const [mandate, accounts, music] = await Promise.all([
    api.GET("/brands/{brandId}/mandate", { params: { path } }),
    api.GET("/brands/{brandId}/accounts", { params: { path } }),
    api.GET("/brands/{brandId}/music", { params: { path } }),
  ]);
  if (mandate.response.status === 401) throw redirect("/login");
  if (!mandate.data) throw new Response(null, { status: mandate.response.status });
  // A Client Viewer may read the mandate but not the accounts: the server refuses them, and the page leaves that section out.
  return { ...mandate.data, accounts: accounts.data, music: music.data };
}

/** What the action answers a save with: the new version number, or a message to show. */
export type SettingsResult = { saved: number } | { error: string };

const invalidLimit = "Batas Generation Limit harus berupa angka bulat 1 sampai 10, dan gambar awal minimal tidak boleh lebih besar dari gambar awal maksimal.";

/** The accounts forms post here with an `intent`: "connect" (leaves for Instagram's login), "renew", "revoke" or "record" (an account by hand). */
async function accountAction(brandId: number, intent: string, form: FormData): Promise<PackageResult> {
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
  if (!channel || !handle || [...handle].length > maxHandle) return { error: invalidHandle, field: "handle" };
  const { error, response } = await api.POST("/brands/{brandId}/accounts", { params: { path: { brandId } }, body: { channel, handle, mode: "manual" } });
  if (response.status === 401) throw redirect("/login");
  return error ? refusal(error.error, "handle") : { ok: true, message: "Akun dicatat. Video Version berikutnya yang lulus Final Video QC mendapat paket posting untuk akun ini." };
}

/** The Brand Kit music form posts here with the intent "music": a licence note, its period and the audio file. */
async function musicAction(brandId: number, form: FormData): Promise<FormResult> {
  const music = readMusic(form);
  if (!("file" in music)) return music;
  const { license, validFrom, validUntil, file } = music;
  const { error, response } = await api.POST("/brands/{brandId}/music", {
    params: { path: { brandId } },
    body: { license, validFrom, validUntil, file: "" },
    bodySerializer: () => uploadBody({ license, validFrom, validUntil }, file), // the API reads the text fields before "file"
  });
  if (response.status === 401) throw redirect("/login");
  return error ? musicFailure(error.error) : { ok: true };
}

export async function brandSettingsAction({ params, request }: ActionFunctionArgs): Promise<SettingsResult | PackageResult | FormResult> {
  const form = await request.formData();
  const intent = form.get("intent");
  if (intent === "music") return musicAction(Number(params.brandId), form);
  if (typeof intent === "string") return accountAction(Number(params.brandId), intent, form);
  const limit = {
    stillsMin: Number(form.get("stillsMin")),
    stillsMax: Number(form.get("stillsMax")),
    talkingTakes: Number(form.get("talkingTakes")),
    actionCorrectionRounds: Number(form.get("actionCorrectionRounds")),
  };
  if (!Object.values(limit).every((n) => Number.isInteger(n) && n >= 1 && n <= 10) || limit.stillsMin > limit.stillsMax) return { error: invalidLimit };
  const ids = (name: string) => form.getAll(name).map(Number);
  const { data, error, response } = await api.PUT("/brands/{brandId}/mandate", {
    params: { path: { brandId: Number(params.brandId) } },
    body: {
      baseVersion: Number(form.get("baseVersion")),
      approvalAndQcRequired: form.get("approvalAndQcRequired") === "true",
      approvalPolicy: form.get("approvalPolicy") === "all" ? "all" : "any",
      segregationOfDuties: form.get("segregationOfDuties") === "true",
      autoPublication: form.get("autoPublication") === "true",
      generationLimit: limit,
      brandApproverIds: ids("brandApproverIds"),
      publisherIds: ids("publisherIds"),
    },
  });
  if (response.status === 401) throw redirect("/login");
  return data ? { saved: data.version } : { error: errorMessage(error?.error) };
}

type Mandate = Awaited<ReturnType<typeof brandSettingsLoader>>;

/** The settings of a version as form state; the form is dirty while its state differs from this. */
function toDraft({ version }: Mandate) {
  return {
    approvalAndQcRequired: version.approvalAndQcRequired,
    approvalPolicy: version.approvalPolicy,
    segregationOfDuties: version.segregationOfDuties,
    autoPublication: version.autoPublication,
    stillsMin: String(version.generationLimit.stillsMin),
    stillsMax: String(version.generationLimit.stillsMax),
    talkingTakes: String(version.generationLimit.talkingTakes),
    actionCorrectionRounds: String(version.generationLimit.actionCorrectionRounds),
    brandApproverIds: version.brandApprovers.map((p) => p.id).sort((a, b) => a - b),
    publisherIds: version.publishers.map((p) => p.id).sort((a, b) => a - b),
  };
}

/** The same form state from the values kept when a session ended. */
function keptDraft(was: URLSearchParams): ReturnType<typeof toDraft> {
  const text = (name: string) => was.get(name) ?? "";
  return {
    approvalAndQcRequired: text("approvalAndQcRequired") === "true",
    approvalPolicy: text("approvalPolicy") === "all" ? "all" : "any",
    segregationOfDuties: text("segregationOfDuties") === "true",
    autoPublication: text("autoPublication") === "true",
    stillsMin: text("stillsMin"),
    stillsMax: text("stillsMax"),
    talkingTakes: text("talkingTakes"),
    actionCorrectionRounds: text("actionCorrectionRounds"),
    brandApproverIds: was.getAll("brandApproverIds").map(Number),
    publisherIds: was.getAll("publisherIds").map(Number),
  };
}

/** The Brand Mandate: an Account Manager of the Brand changes it, every other role reads it. */
export function BrandSettingsPage() {
  const mandate = useLoaderData<typeof brandSettingsLoader>();
  const agencyRole = useRouteLoaderData<typeof appLoader>("app")?.user.agencyRole;
  const result = useActionData<SettingsResult>();
  const { brand, canManage, version, accounts, music } = mandate;
  const reduced = useIsReadOnly(brand.id);
  const isApprover = useBrandRoles(brand.id).includes("brand_approver");
  const saved = result && "saved" in result ? result.saved : undefined;
  useEffect(() => {
    if (saved) toast(`Versi ${saved} tersimpan dan berlaku sekarang.`);
  }, [saved]);
  return (
    <div className="flex w-full max-w-3xl flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Pengaturan Brand"
        description={`Aturan persetujuan, QC, dan publikasi untuk ${brand.name}.`}
        actions={
          // The access page opens for an Agency Admin and an Account Manager only.
          agencyRole === "agency_admin" || agencyRole === "account_manager" ? (
            <Button variant="outline" className="max-md:h-11" render={<Link to={`/clients/${brand.clientId}/brands/${brand.id}`} />}>
              Akses Brand
            </Button>
          ) : undefined
        }
      />
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-meta text-muted-foreground">
        <Badge variant="secondary">Versi {version.version}</Badge>
        <span>{version.version === 1 ? "Pengaturan awal Brand" : `Diubah ${version.createdBy ? `oleh ${version.createdBy} ` : ""}pada ${dateTime(version.createdAt)}`}</span>
      </div>
      {canManage ? null : (
        <Alert role="status">
          <InfoIcon />
          <AlertTitle>Hanya bisa dilihat</AlertTitle>
          <AlertDescription>
            Aturan persetujuan Brand hanya bisa diubah oleh Account Manager Brand ini, karena aturan ini menentukan siapa yang menyetujui dan menayangkan video. Minta
            Account Manager Brand ini jika Anda perlu perubahan.
          </AlertDescription>
        </Alert>
      )}
      {missingSelections(mandate)
        .filter((role) => !reduced || (role === "brand_approver" && isApprover))
        .map((role) => (
          <MissingSelectionWarning key={role} role={role} mandate={mandate} />
        ))}
      {reduced ? null : (
        <Alert role="note">
          <InfoIcon />
          <AlertTitle>Alur publikasi</AlertTitle>
          <AlertDescription>{publicationSummary(accounts?.accounts ?? [], version)}</AlertDescription>
        </Alert>
      )}
      {reduced || !accounts ? null : <AccountsSection accounts={accounts.accounts} canManage={accounts.canManage} canConnect={accounts.canConnect} />}
      {reduced || !music ? null : <MusicSection tracks={music.tracks} canManage={music.canManage} />}
      {/* A new version remounts the form, so its state always starts from the version in force. */}
      <MandateForm key={version.version} mandate={mandate} error={result && "error" in result ? result.error : undefined} />
      {agencyRole === "agency_admin" ? (
        <Section title="Hapus permanen media">
          <p className="text-sm text-muted-foreground">
            Hapus permanen semua file media Brand ini dari penyimpanan, misalnya setelah kontrak Client berakhir. Catatan tetap tersimpan, dan Character dan Voice milik Agency tidak ikut dihapus.
          </p>
          <div>
            <PurgeBrand brandId={brand.id} />
          </div>
        </Section>
      ) : null}
    </div>
  );
}

function SwitchRow({ id, label, description, checked, disabled, onChange }: { id: string; label: string; description: string; checked: boolean; disabled: boolean; onChange: (v: boolean) => void }) {
  return (
    <DataListRow
      title={<label htmlFor={id}>{label}</label>}
      meta={<span id={`${id}-help`}>{description}</span>}
      trailing={<Switch id={id} checked={checked} disabled={disabled} onCheckedChange={onChange} aria-describedby={`${id}-help`} />}
    />
  );
}

function MandateForm({ mandate, error }: { mandate: Mandate; error: string | undefined }) {
  const { brand, canManage, version, candidates } = mandate;
  // A Client Viewer or Brand Approver reads the rules that concern them; publication and generation internals are for the working roles.
  const reduced = useIsReadOnly(brand.id);
  const item = `mandate:${brand.id}`;
  const kept = useKept(item);
  // A person who lost the role or was disabled is no longer a candidate; the server refuses them, so a change drops them.
  const [draft, setDraft] = useState(() => {
    if (!canManage) return toDraft(mandate);
    const d = kept ? keptDraft(kept.values) : toDraft(mandate);
    const keep = (ids: number[], list: { id: number }[]) => ids.filter((id) => list.some((p) => p.id === id));
    return { ...d, brandApproverIds: keep(d.brandApproverIds, candidates.brandApprovers), publisherIds: keep(d.publisherIds, candidates.publishers) };
  });
  const set = <K extends keyof typeof draft>(key: K, value: (typeof draft)[K]) => setDraft((d) => ({ ...d, [key]: value }));
  const saving = useNavigation().state !== "idle";
  const dirty = JSON.stringify(draft) !== JSON.stringify(toDraft(mandate));
  const toggle = (key: "brandApproverIds" | "publisherIds", id: number, on: boolean) =>
    set(key, (on ? [...draft[key], id] : draft[key].filter((x) => x !== id)).sort((a, b) => a - b));
  const limits = [
    ["stillsMin", "Gambar awal per Shot, minimal"],
    ["stillsMax", "Gambar awal per Shot, maksimal"],
    ["talkingTakes", "Take bicara per Shot"],
    ["actionCorrectionRounds", "Ronde koreksi aksi per Shot"],
  ] as const;
  const people = [
    { key: "brandApproverIds", legend: "Brand Approver yang berwenang", list: candidates.brandApprovers, current: version.brandApprovers },
    // Publishers are staff, so a Client role gets no list of them.
    ...(reduced ? [] : [{ key: "publisherIds", legend: "Publisher yang berwenang", list: candidates.publishers, current: version.publishers } as const]),
  ] as const;
  return (
    <Form method="post" className="flex flex-col gap-8" noValidate>
      <UnsavedWork item={item} kept={kept} />
      {/* Restored values were chosen over the version the person saw then, so the server still notices a newer one. */}
      <input type="hidden" name="baseVersion" value={kept?.values.get("baseVersion") ?? version.version} />
      <input type="hidden" name="approvalAndQcRequired" value={String(draft.approvalAndQcRequired)} />
      <input type="hidden" name="approvalPolicy" value={draft.approvalPolicy} />
      <input type="hidden" name="segregationOfDuties" value={String(draft.segregationOfDuties)} />
      <input type="hidden" name="autoPublication" value={String(draft.autoPublication)} />
      {draft.brandApproverIds.map((id) => (
        <input key={id} type="hidden" name="brandApproverIds" value={id} />
      ))}
      {draft.publisherIds.map((id) => (
        <input key={id} type="hidden" name="publisherIds" value={id} />
      ))}

      {reduced ? null : (
        <Section title="Publikasi">
          <DataList>
            <SwitchRow
              id="auto-publication"
              label="Terbitkan otomatis"
              description="Paket posting yang lulus QC dan mendapat persetujuan yang diwajibkan dikirim tanpa Publisher, setelah hak dan klaim diperiksa ulang. TikTok tetap menerima paket posting siap unggah sampai audit Direct Post lolos."
              checked={draft.autoPublication}
              disabled={!canManage}
              onChange={(v) => set("autoPublication", v)}
            />
          </DataList>
        </Section>
      )}

      <Section title="Persetujuan dan QC">
        <DataList>
          <SwitchRow
            id="approval-and-qc"
            label="Persetujuan Brand dan QC manusia wajib"
            description="Aktif: QC Reviewer meluluskan Take dan video akhir, lalu Brand Approver menyetujui setiap paket posting. Nonaktif: Automated QC yang memutuskan dan paket posting tidak membutuhkan Brand Approver."
            checked={draft.approvalAndQcRequired}
            disabled={!canManage}
            onChange={(v) => set("approvalAndQcRequired", v)}
          />
          {draft.approvalAndQcRequired ? (
            <>
              <li className="py-3">
                <FieldSet>
                  <FieldLegend variant="label">Syarat persetujuan</FieldLegend>
                  <RadioGroup value={draft.approvalPolicy} onValueChange={(v) => set("approvalPolicy", v === "all" ? "all" : "any")} disabled={!canManage} aria-label="Syarat persetujuan">
                    <Field orientation="horizontal" className="items-start">
                      <RadioGroupItem id="policy-any" value="any" />
                      <FieldContent>
                        <FieldLabel htmlFor="policy-any" className="font-normal">
                          Salah satu Brand Approver
                        </FieldLabel>
                        <FieldDescription>Satu persetujuan sudah cukup. Satu Revision Request tetap menahan paket posting.</FieldDescription>
                      </FieldContent>
                    </Field>
                    <Field orientation="horizontal" className="items-start">
                      <RadioGroupItem id="policy-all" value="all" />
                      <FieldContent>
                        <FieldLabel htmlFor="policy-all" className="font-normal">
                          Semua Brand Approver
                        </FieldLabel>
                        <FieldDescription>Setiap Brand Approver yang berwenang harus menyetujui.</FieldDescription>
                      </FieldContent>
                    </Field>
                  </RadioGroup>
                </FieldSet>
              </li>
              <SwitchRow
                id="segregation"
                label="Pemeriksa tidak boleh menilai hasilnya sendiri"
                description="QC Reviewer tidak boleh meluluskan Take yang ia buat sendiri. Berlaku untuk QC manusia."
                checked={draft.segregationOfDuties}
                disabled={!canManage}
                onChange={(v) => set("segregationOfDuties", v)}
              />
            </>
          ) : null}
        </DataList>
      </Section>

      {reduced ? null : (
        <Section title="Generation Limit">
          <p className="text-sm text-muted-foreground">Batas percobaan per Shot untuk tiap langkah. Percobaan yang gagal ikut dihitung. Isi angka 1 sampai 10.</p>
          <div className="grid gap-4 sm:grid-cols-2">
            {limits.map(([key, label]) => (
              <Field key={key}>
                <FieldLabel htmlFor={`limit-${key}`}>{label}</FieldLabel>
                <Input
                  id={`limit-${key}`}
                  name={key}
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={10}
                  value={draft[key]}
                  disabled={!canManage}
                  onChange={(e) => set(key, e.target.value)}
                  className="max-md:h-11"
                />
              </Field>
            ))}
          </div>
        </Section>
      )}

      <Section title="Orang yang berwenang">
        <p className="text-sm text-muted-foreground">Hanya orang yang dipilih di sini yang dapat memutuskan atas nama mandat ini. Pilihan diambil dari peran mereka di Brand.</p>
        <div className="flex flex-col gap-6">
          {people.map(({ key, legend, list, current }) => (
            <FieldSet key={key}>
              <FieldLegend variant="label">{legend}</FieldLegend>
              {canManage ? (
                list.length === 0 ? (
                  <p className="text-sm text-muted-foreground">
                    Belum ada yang memegang peran ini. Beri peran di{" "}
                    <Link to={`/clients/${brand.clientId}/brands/${brand.id}`} className="font-medium text-primary underline underline-offset-4">
                      halaman anggota Brand
                    </Link>
                    .
                  </p>
                ) : (
                  <div className="flex flex-col gap-3">
                    {list.map((p) => (
                      <Field key={p.id} orientation="horizontal">
                        <Checkbox id={`${key}-${p.id}`} checked={draft[key].includes(p.id)} onCheckedChange={(on) => toggle(key, p.id, on)} />
                        <FieldLabel htmlFor={`${key}-${p.id}`} className="font-normal break-all">
                          {p.email}
                        </FieldLabel>
                      </Field>
                    ))}
                  </div>
                )
              ) : current.length === 0 ? (
                <p className="text-sm text-muted-foreground">Belum ada yang dipilih.</p>
              ) : (
                <ul className="flex flex-col gap-1 text-sm">
                  {current.map((p) => (
                    <li key={p.id} className="break-all">
                      {p.email}
                    </li>
                  ))}
                </ul>
              )}
            </FieldSet>
          ))}
        </div>
      </Section>

      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      {canManage ? (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <Button type="submit" disabled={!dirty} loading={saving} className="max-md:h-11">
            Simpan sebagai versi baru
          </Button>
          <p className="text-sm text-muted-foreground">Setiap perubahan membuat versi baru dan tercatat di jejak audit. Versi lama tidak berubah.</p>
        </div>
      ) : null}
    </Form>
  );
}
