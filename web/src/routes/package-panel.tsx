import { SparklesIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { redirect, useFetcher, useNavigate, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { DetailList } from "@/design-system/components/detail-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { FoldedGroup } from "@/design-system/components/folded-group";
import { PublicationStatusBadge } from "@/design-system/components/publication-status-badge";
import { Section } from "@/design-system/components/section";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { seconds } from "@/lib/format";
import { UnsavedWork, useKept, type UnsavedWorkRef } from "@/lib/unsaved-work";
import { errorMessage } from "@/messages";
import { decisionLabel } from "@/routes/approval-form";
import { accountName, accountNames, byAccount, captionSourceLabel, packageEdited, readPackage, reviewLink, splitSuperseded, type PackageResult, type PublicationPackage } from "@/routes/publication-form";

type Claim = components["schemas"]["ApprovedClaim"];

/** "Simpan", "Ajukan" and "Draf caption dengan AI" post here, each with its own `intent`. Submitting saves what the form says first. */
export async function packageAction({ params, request }: ActionFunctionArgs): Promise<PackageResult> {
  const form = await request.formData();
  const path = { brandId: Number(params.brandId), packageId: Number(params.packageId) };
  const intent = form.get("intent");
  if (intent === "draft") {
    const { error, response } = await api.POST("/brands/{brandId}/publication-packages/{packageId}/caption-drafts", { params: { path } });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true, message: "Draf caption dari AI siap. Periksa sebelum mengajukan." };
  }

  const durationMs = Number(form.get("durationMs"));
  const body = readPackage(form, durationMs);
  if ("error" in body) return body;
  const saved = await api.PUT("/brands/{brandId}/publication-packages/{packageId}", { params: { path }, body });
  if (saved.response.status === 401) throw redirect("/login");
  if (saved.error) return { error: errorMessage(saved.error.error) };
  if (intent !== "submit") return { ok: true, message: saved.response.status === 201 ? "Versi baru tersimpan sebagai draf." : "Perubahan disimpan." };

  const submitted = await api.POST("/brands/{brandId}/publication-packages/{packageId}/submissions", { params: { path } });
  if (submitted.response.status === 401) throw redirect("/login");
  return submitted.error ? { error: errorMessage(submitted.error.error) } : { ok: true, message: "Paket posting diajukan." };
}

/** What Auto Publication does with a package, shown wherever packages are followed while the Brand Mandate has it on. */
export function AutoPublicationNote() {
  return (
    <Alert role="status">
      <AlertDescription>
        Fitur Terbitkan otomatis aktif. Paket posting yang lulus QC, dan disetujui bila persetujuan diwajibkan, langsung dijadwalkan dan dikirim tanpa Publisher, setelah hak dan klaim diperiksa ulang. Instagram dikirim lewat API; untuk
        TikTok, Publisher mengunggah sendiri paket posting yang sudah siap.
      </AlertDescription>
    </Alert>
  );
}

/** What the platform does with a draft package while the Brand Mandate waives Approval and has Auto Publication on. */
function AutoSubmitNote() {
  return (
    <Alert role="status">
      <AlertDescription>
        Paket posting diajukan otomatis begitu caption dari AI siap, karena aturan persetujuan Brand tidak mewajibkan persetujuan. Tidak ada yang perlu mengajukan. Bila caption AI gagal, tulis caption sendiri lalu ajukan.
      </AlertDescription>
    </Alert>
  );
}

/** The packages of one Variant, one block per account and channel for its current Video Version; older Video Versions are folded away. Without `canManage` they are read-only. */
export function PackagesSection({ brandId, packages, canManage, autoPublication, autoSubmit }: { brandId: number; packages: PublicationPackage[]; canManage: boolean; autoPublication: boolean; autoSubmit: boolean }) {
  if (packages.length === 0) {
    return <EmptyState title="Belum ada paket posting" description="Paket posting dibuat otomatis untuk setiap akun Brand setelah Video Version lulus Final Video QC." />;
  }
  const { current, previous } = splitSuperseded(packages);
  const drafts = canManage ? current.filter((p) => p.status === "draft" && p.caption !== "") : [];
  const blocks = (list: PublicationPackage[]) =>
    [...list].sort((a, b) => b.videoVersionNumber - a.videoVersionNumber || byAccount(a, b)).map((p) => <PackageBlock key={p.id} brandId={brandId} pack={p} canManage={canManage} />);
  return (
    <div className="flex flex-col gap-10">
      {autoPublication ? <AutoPublicationNote /> : null}
      {autoSubmit ? <AutoSubmitNote /> : null}
      {drafts.length > 1 ? <SubmitAll brandId={brandId} drafts={drafts} packages={packages} /> : null}
      {blocks(current)}
      {previous.length > 0 ? <FoldedGroup title={`Versi sebelumnya (${previous.length})`}>{blocks(previous)}</FoldedGroup> : null}
    </div>
  );
}

/** Leads to the page that shows the video once with all its accounts, where one action submits them. What is typed but not saved would be lost there, so it is saved first. */
function SubmitAll({ brandId, drafts, packages }: { brandId: number; drafts: PublicationPackage[]; packages: PublicationPackage[] }) {
  const navigate = useNavigate();
  const [unsaved, setUnsaved] = useState<PublicationPackage[]>([]);
  const open = () => {
    // Every form on the page, not only the drafts': a new version of a submitted package may be half written.
    const edited = packages.filter((p) => {
      const form = document.getElementById(`package-${p.id}-form`) as HTMLFormElement | null;
      return form !== null && packageEdited(new FormData(form), p);
    });
    setUnsaved(edited);
    if (edited.length === 0) void navigate(reviewLink(brandId, drafts[0]!));
  };
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <p className="text-muted-foreground">{`${drafts.length} paket posting untuk video ini masih draf.`}</p>
        <Button type="button" variant="outline" onClick={open} className="max-md:h-11 max-md:w-full">
          Tinjau dan ajukan sekaligus
        </Button>
      </div>
      {unsaved.length > 0 ? (
        <Alert variant="destructive">
          <AlertDescription>{`Simpan dulu perubahan di ${accountNames(unsaved)}, lalu tekan Tinjau dan ajukan sekaligus lagi.`}</AlertDescription>
        </Alert>
      ) : null}
    </div>
  );
}

function PackageBlock({ brandId, pack, canManage }: { brandId: number; pack: PublicationPackage; canManage: boolean }) {
  const submitted = pack.status === "submitted";
  const [revising, setRevising] = useState(useKept(`package:${pack.id}`) !== null);
  const editing = canManage && (!submitted || revising);
  const stopRevising = useCallback(() => setRevising(false), []);
  return (
    <Section
      title={accountName(pack)}
      action={<PublicationStatusBadge status={pack.publicationStatus} version={pack.version} />}
    >
      {editing ? (
        <PackageForm brandId={brandId} pack={pack} revising={submitted} onSaved={stopRevising} />
      ) : (
        <>
          <PackageFacts pack={pack} />
          {canManage && submitted ? (
            <div>
              <Button variant="outline" className="max-md:h-11" onClick={() => setRevising(true)}>
                Buat versi baru
              </Button>
            </div>
          ) : null}
        </>
      )}
    </Section>
  );
}

function PackageFacts({ pack }: { pack: PublicationPackage }) {
  return (
    <DetailList
      items={[
        { label: "Caption", value: pack.caption ? <span className="whitespace-pre-line">{pack.caption}</span> : "Belum ada caption" },
        { label: "Sumber caption", value: captionSourceLabel[pack.captionSource] },
        { label: "Klaim disetujui yang dikutip", value: pack.claims.length ? pack.claims.map((c) => c.text).join("; ") : "Tidak ada" },
        { label: "Cover", value: `Detik ke-${seconds(pack.coverMs)}` },
        { label: "Video Version", value: `Versi ${pack.videoVersionNumber}` },
        { label: "AI Disclosure", value: "Aktif" },
        ...(pack.approval?.decisions.length
          ? [
              {
                label: "Keputusan Brand Approver",
                value: (
                  <ul className="flex flex-col gap-1">
                    {pack.approval.decisions.map((d) => (
                      <li key={`${d.approver}-${d.decidedAt}`}>{`${d.approver} ${decisionLabel[d.decision].toLowerCase()}${d.comment ? `: ${d.comment}` : ""}`}</li>
                    ))}
                  </ul>
                ),
              },
            ]
          : []),
      ]}
    />
  );
}

// Mounted only while editing, so each opening starts with a fresh fetcher and the package's current values.
function PackageForm({ brandId, pack, revising, onSaved }: { brandId: number; pack: PublicationPackage; revising: boolean; onSaved: () => void }) {
  const fetcher = useFetcher<PackageResult>();
  const [claims, setClaims] = useState<Claim[] | null>(null);
  useEffect(() => {
    void api.GET("/brands/{brandId}/claims", { params: { path: { brandId } } }).then(({ data }) => setClaims(data?.claims.filter((c) => c.status === "active") ?? []));
  }, [brandId]);

  const sending = fetcher.state !== "idle" ? String(fetcher.formData?.get("intent")) : null;
  // Not only when idle: a submitted package leaves this form while the page reloads, and the answer must still be heard.
  const result = fetcher.data;
  const error = result && "error" in result ? result.error : undefined;
  const done = result && "ok" in result ? result : undefined;
  useEffect(() => {
    if (!done) return;
    toast(done.message);
    onSaved();
  }, [done, onSaved]);

  // A saved or drafted package comes back with new values; the key makes the fields show them.
  const formKey = `${pack.version}:${pack.caption}:${pack.coverMs}:${pack.claims.map((c) => c.id).join()}`;
  const action = `/brands/${brandId}/publication-packages/${pack.id}`;
  const [firstKey] = useState(formKey);
  const item = `package:${pack.id}`;
  const recalled = useKept(item);
  const kept = formKey === firstKey ? recalled : null;
  const was = kept?.values;
  const unsaved = useRef<UnsavedWorkRef>(null);
  const cited = new Set(was ? was.getAll("claimId").map(Number) : pack.claims.map((c) => c.id));
  const id = `package-${pack.id}`;
  // Cited Claims that are no longer offered (revoked, expired) stay visible so the person can drop them.
  const offered = claims ?? [];
  const stale = pack.claims.filter((c) => claims && !offered.some((o) => o.id === c.id));
  return (
    <fetcher.Form key={formKey} method="post" action={action} noValidate id={`${id}-form`} className="flex flex-col gap-6">
      <UnsavedWork ref={unsaved} item={item} kept={kept} saved={done} />
      <input type="hidden" name="durationMs" value={pack.durationMs} />
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor={`${id}-caption`}>Caption</FieldLabel>
          <Textarea id={`${id}-caption`} name="caption" defaultValue={was?.get("caption") ?? pack.caption} rows={5} />
          <FieldDescription>
            {revising
              ? `Versi ${pack.version} sudah diajukan dan tidak berubah. Perubahan Anda disimpan sebagai versi ${pack.version + 1}.`
              : `${captionSourceLabel[pack.captionSource]}. Hanya boleh mengutip klaim disetujui yang berlaku untuk semua SKU di video ini.`}
          </FieldDescription>
        </Field>
        <FieldSet>
          <FieldLegend variant="label">Klaim disetujui yang dikutip</FieldLegend>
          {claims === null ? <FieldDescription>Memuat klaim yang disetujui...</FieldDescription> : null}
          {/* Until the choices load, the citations still belong to the form: a save must not drop them, nor their arrival count as a change. */}
          {claims === null ? [...cited].map((c) => <input key={c} type="hidden" name="claimId" value={c} />) : null}
          {claims && offered.length + stale.length === 0 ? <FieldDescription>Brand ini belum punya klaim disetujui yang berlaku.</FieldDescription> : null}
          {[...offered.map((c) => ({ id: c.id, text: c.versions[0]!.text })), ...stale].map((c) => (
            <Field key={c.id} orientation="horizontal">
              <Checkbox id={`${id}-claim-${c.id}`} name="claimId" value={String(c.id)} defaultChecked={cited.has(c.id)} />
              <FieldLabel htmlFor={`${id}-claim-${c.id}`} className="font-normal">
                {c.text}
              </FieldLabel>
            </Field>
          ))}
        </FieldSet>
        <Field>
          <FieldLabel htmlFor={`${id}-cover`}>Cover (detik ke-)</FieldLabel>
          <Input id={`${id}-cover`} name="coverSeconds" inputMode="decimal" defaultValue={was?.get("coverSeconds") ?? seconds(pack.coverMs)} autoComplete="off" className="max-md:h-11 sm:max-w-40" />
          <FieldDescription>Frame video yang jadi cover, dari 0 sampai {seconds(pack.durationMs)} detik.</FieldDescription>
        </Field>
        <Field orientation="horizontal">
          <Checkbox id={`${id}-disclosure`} checked disabled aria-describedby={`${id}-disclosure-note`} />
          <FieldContent>
            <FieldLabel htmlFor={`${id}-disclosure`} className="font-normal">
              AI Disclosure
            </FieldLabel>
            <FieldDescription id={`${id}-disclosure-note`}>Selalu aktif di setiap paket posting dan tidak bisa dimatikan.</FieldDescription>
          </FieldContent>
        </Field>
      </FieldGroup>
      <div className="flex flex-col gap-2 sm:flex-row sm:justify-end">
        {revising ? (
          <>
            <Button type="button" variant="outline" className="max-md:h-11" onClick={() => unsaved.current?.leave(onSaved)}>
              Batal
            </Button>
            <Button type="submit" name="intent" value="edit" loading={sending === "edit"} className="max-md:h-11">
              Simpan versi baru
            </Button>
          </>
        ) : (
          <>
            {/* The draft replaces what is in the form, so it asks first, like leaving. */}
            <Button type="button" variant="outline" loading={sending === "draft"} disabled={sending !== null} className="max-md:h-11" onClick={() => unsaved.current?.leave(() => void fetcher.submit({ intent: "draft" }, { method: "post", action }))}>
              <SparklesIcon data-icon="inline-start" />
              Draf caption dengan AI
            </Button>
            <Button type="submit" name="intent" value="edit" variant="outline" loading={sending === "edit"} disabled={sending !== null} className="max-md:h-11">
              Simpan
            </Button>
            <Button type="submit" name="intent" value="submit" loading={sending === "submit"} disabled={sending !== null} className="max-md:h-11">
              Ajukan
            </Button>
          </>
        )}
      </div>
    </fetcher.Form>
  );
}
