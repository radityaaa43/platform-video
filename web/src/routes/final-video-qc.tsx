import { UploadIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { redirect, useFetcher, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { Textarea } from "@/design-system/ui/textarea";
import { errorMessage } from "@/messages";
import { finalAspects, parseAssets } from "@/routes/final-qc-form";
import { pickFile, uploadBody } from "@/routes/library-upload";

type VideoVersion = components["schemas"]["VideoVersion"];
type Claim = components["schemas"]["ApprovedClaim"];
type Result = { ok: true } | { error: string };

const failures: Record<string, string> = {
  no_file: "Pilih video MP4 hasil finishing terlebih dahulu.",
  unsupported_type: "Jenis berkas tidak didukung. Gunakan video MP4.",
  invalid_assets: "Tulis setiap aset tambahan di satu baris dengan format: nama | lisensi.",
  version_not_locked: "Versi storyboard ini belum terkunci. Kunci dulu, lalu unggah External Finish.",
  forbidden: "Hanya Editor dan Account Manager yang bisa mengunggah External Finish.",
  claim_not_approved: "Salah satu Approved Claim yang dideklarasikan tidak berlaku untuk SKU storyboard ini (dicabut, kedaluwarsa, belum mulai, atau di luar cakupan). Pilih Claim lain.",
};
const failure = (code: string | undefined): Result => ({ error: (code && failures[code]) || errorMessage(code) });

/** "Unggah External Finish" posts here: the MP4 finished outside the platform, with the extra assets and Approved Claims it declares. */
export async function externalFinishAction({ params, request }: ActionFunctionArgs): Promise<Result> {
  const form = await request.formData();
  const assets = parseAssets(String(form.get("assets") ?? ""));
  if (!assets) return failure("invalid_assets");
  const file = pickFile(form, failures);
  if (!(file instanceof File)) return "error" in file ? file : failure("no_file");
  const text = { assets: JSON.stringify(assets), claimIds: JSON.stringify(form.getAll("claimId").map(Number)) }; // the API reads these before "file"
  const { error, response } = await api.POST("/brands/{brandId}/storyboard-versions/{versionId}/external-finishes", {
    params: { path: { brandId: Number(params.brandId), versionId: Number(params.versionId) } },
    body: { file: "" },
    bodySerializer: () => uploadBody(text, file),
  });
  if (response.status === 401) throw redirect("/login");
  return error ? failure(error.error) : { ok: true };
}

/** A button that opens the External Finish form. */
function ExternalFinishDialog({ brandId, versionId }: { brandId: number; versionId: number }) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button variant="outline" className="max-md:h-11">
            <UploadIcon data-icon="inline-start" />
            Unggah External Finish
          </Button>
        }
      />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Unggah External Finish</DialogTitle>
          <DialogDescription>Video yang Anda finishing di luar platform menjadi Video Version baru dan menjalani Final Video QC sendiri. Isinya tidak dianggap sama dengan manifes storyboard ini.</DialogDescription>
        </DialogHeader>
        <FinishForm brandId={brandId} versionId={versionId} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher, an empty form and the Brand's current Claims.
function FinishForm({ brandId, versionId, onDone }: { brandId: number; versionId: number; onDone: () => void }) {
  const fetcher = useFetcher<Result>();
  const [claims, setClaims] = useState<Claim[] | null>(null);
  useEffect(() => {
    void api.GET("/brands/{brandId}/claims", { params: { path: { brandId } } }).then(({ data }) => setClaims(data?.claims.filter((c) => c.status === "active") ?? []));
  }, [brandId]);
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" action={`/brands/${brandId}/storyboard-versions/${versionId}/external-finishes`} encType="multipart/form-data" noValidate className="flex flex-col gap-6">
      <FieldGroup>
        <Field data-invalid={error ? true : undefined}>
          <FieldLabel htmlFor="finish-file">Video hasil finishing</FieldLabel>
          <Input id="finish-file" name="file" type="file" accept="video/mp4" autoFocus className="max-md:h-11" aria-describedby={error ? "finish-hint finish-error" : "finish-hint"} {...(error ? { "aria-invalid": true } : {})} />
          <FieldDescription id="finish-hint">Video MP4 H.264 hingga 60 detik. Ukuran paling besar 50 MB.</FieldDescription>
          {error ? <FieldError id="finish-error">{error}</FieldError> : null}
        </Field>
        <Field>
          <FieldLabel htmlFor="finish-assets">Aset tambahan (opsional)</FieldLabel>
          <Textarea id="finish-assets" name="assets" rows={3} placeholder="Musik latar | Lisensi stok #7" />
          <FieldDescription>Satu aset per baris: nama | lisensi. Hanya aset di luar yang sudah ada di storyboard.</FieldDescription>
        </Field>
        <FieldSet>
          <FieldLegend variant="label">Approved Claim tambahan (opsional)</FieldLegend>
          {claims === null ? <FieldDescription>Memuat Approved Claim...</FieldDescription> : null}
          {claims?.length === 0 ? <FieldDescription>Brand ini belum punya Approved Claim yang berlaku.</FieldDescription> : null}
          {claims?.map((c) => (
            <Field key={c.id} orientation="horizontal">
              <Checkbox id={`finish-claim-${c.id}`} name="claimId" value={String(c.id)} />
              <FieldLabel htmlFor={`finish-claim-${c.id}`} className="font-normal">
                {c.versions[0]?.text}
              </FieldLabel>
            </Field>
          ))}
          <FieldDescription>Claim yang diucapkan atau ditulis di video dan belum ada di storyboard. Harus berlaku untuk SKU-nya.</FieldDescription>
        </FieldSet>
      </FieldGroup>
      <Button type="submit" loading={fetcher.state !== "idle"} className="max-md:h-11">
        Unggah
      </Button>
    </fetcher.Form>
  );
}

/**
 * Where a Video Version stands in Final Video QC, and what it declares when it is an External Finish. A Video Version with no
 * review, or with one FAIL, is not packageable. An Editor can upload an External Finish; it gets its own Final Video QC.
 */
export function FinalQCPanel({ brandId, versionId, current, canFinish }: { brandId: number; versionId: number; current?: VideoVersion; canFinish: boolean }) {
  const qc = current?.qc;
  const ext = current?.external;
  if (!current && !canFinish) return null;
  return (
    <div className="flex flex-col gap-4 border-t pt-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="font-semibold">Final Video QC</h3>
          {current ? (
            <>
              <StatusBadge tone={qc ? (qc.result === "PASS" ? "pass" : "fail") : "waiting"}>{qc ? (qc.result === "PASS" ? "Lulus" : "Gagal") : "Belum ditinjau"}</StatusBadge>
              <StatusBadge tone={current.packageable ? "pass" : qc ? "fail" : "neutral"}>{current.packageable ? "Bisa dikemas" : "Belum bisa dikemas"}</StatusBadge>
            </>
          ) : null}
        </div>
        {canFinish ? <ExternalFinishDialog brandId={brandId} versionId={versionId} /> : null}
      </div>
      {qc ? (
        <>
          <DetailList
            items={[
              { label: "Peninjau", value: qc.reviewer ?? "Automated QC" },
              { label: "Brand Mandate", value: `Versi ${qc.mandateVersion}` },
              ...(qc.notes ? [{ label: "Catatan", value: qc.notes }] : []),
            ]}
          />
          <DataList>
            {finalAspects.filter((a) => qc.aspects[a.key]).map((a) => (
              <DataListRow key={a.key} title={a.label} trailing={<StatusBadge tone={qc.aspects[a.key] === "PASS" ? "pass" : "fail"}>{qc.aspects[a.key] === "PASS" ? "Lulus" : "Gagal"}</StatusBadge>} />
            ))}
          </DataList>
          {!current?.packageable ? <p className="text-meta text-muted-foreground">Satu aspek yang gagal menahan Video Version ini: belum bisa masuk Publication Package.</p> : null}
        </>
      ) : current ? (
        <p className="text-meta text-muted-foreground">QC Reviewer menilai video ini di Antrean QC. Sebelum lulus, Video Version belum bisa dikemas.</p>
      ) : null}
      {ext ? (
        <>
          <DetailList
            items={[
              { label: "Resolusi berkas", value: `${ext.width}×${ext.height}` },
              { label: "Aset tambahan", value: ext.assets.length ? ext.assets.map((a) => `${a.label} (${a.license})`).join("; ") : "Tidak ada" },
              { label: "Approved Claim", value: ext.claims.length ? ext.claims.map((c) => c.text).join("; ") : "Tidak ada" },
            ]}
          />
          <Alert role="note">
            <AlertTitle>External Finish dinilai dari berkasnya</AlertTitle>
            <AlertDescription>Isinya tidak dianggap sama dengan manifes Storyboard Version dasarnya, jadi Final Video QC memeriksa video yang diunggah.</AlertDescription>
          </Alert>
        </>
      ) : null}
    </div>
  );
}
