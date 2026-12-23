import { UploadIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { redirect, useFetcher, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { FoldedGroup } from "@/design-system/components/folded-group";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { Textarea } from "@/design-system/ui/textarea";
import { errorMessage, refusal } from "@/messages";
import { finalAspects, parseAssets } from "@/routes/final-qc-form";
import { heldLine } from "@/routes/qc-form";
import { pickFile, uploadBody } from "@/routes/library-upload";

type VideoVersion = components["schemas"]["VideoVersion"];
type Claim = components["schemas"]["ApprovedClaim"];
// Where an error belongs: the video, the declared assets, the declared claims, or the form as a whole.
type Target = "file" | "assets" | "claims" | "form";
type Result = { ok: true } | { error: string; target: Target };

const failures: Record<string, string> = {
  no_file: "Pilih video MP4 hasil finishing terlebih dahulu.",
  unsupported_type: "Jenis berkas tidak didukung. Gunakan video MP4.",
  invalid_assets: "Tulis setiap aset tambahan di satu baris dengan format: nama | lisensi.",
  version_not_locked: "Versi storyboard ini belum terkunci. Kunci dulu, lalu unggah External Finish.",
  forbidden: "Hanya Editor dan Account Manager yang bisa mengunggah External Finish.",
  claim_not_approved: "Salah satu klaim disetujui yang dideklarasikan tidak berlaku untuk setiap SKU yang dipakai Shot storyboard ini (dicabut, kedaluwarsa, belum mulai, atau di luar cakupan). Pilih klaim lain.",
  invalid_input: "Aset atau klaim yang dideklarasikan terlalu banyak. Paling banyak 20 aset dan 10 klaim.",
};
const targets: Record<string, Target> = { invalid_assets: "assets", claim_not_approved: "claims", version_not_locked: "form", forbidden: "form", invalid_input: "form" };
// Any other code that blames the input comes from checking the video (missing, too large, not an MP4 H.264, too long); the rest is about the form.
const failure = (code: string | undefined): Result => ({ error: (code && failures[code]) || errorMessage(code), target: (code && targets[code]) || (refusal(code, "file").field ?? "form") });

/** "Unggah External Finish" posts here: the MP4 finished outside the platform, with the extra assets and Approved Claims it declares. */
export async function externalFinishAction({ params, request }: ActionFunctionArgs): Promise<Result> {
  const form = await request.formData();
  const assets = parseAssets(String(form.get("assets") ?? ""));
  if (!assets) return failure("invalid_assets");
  const file = pickFile(form, failures);
  if (!(file instanceof File)) return "error" in file ? { error: file.error, target: "file" } : failure("no_file");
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
  const failed = fetcher.data && "error" in fetcher.data ? fetcher.data : undefined;
  const errorOf = (target: Target) => (failed?.target === target ? failed.error : undefined);
  const [fileError, assetsError, claimsError, formError] = [errorOf("file"), errorOf("assets"), errorOf("claims"), errorOf("form")];
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" action={`/brands/${brandId}/storyboard-versions/${versionId}/external-finishes`} encType="multipart/form-data" noValidate className="flex flex-col gap-6">
      <FieldGroup>
        <Field data-invalid={fileError ? true : undefined}>
          <FieldLabel htmlFor="finish-file">Video hasil finishing</FieldLabel>
          <Input id="finish-file" name="file" type="file" accept="video/mp4" autoFocus className="max-md:h-11" aria-describedby={fileError ? "finish-hint finish-file-error" : "finish-hint"} {...(fileError ? { "aria-invalid": true } : {})} />
          <FieldDescription id="finish-hint">Video MP4 H.264 hingga 60 detik. Ukuran paling besar 50 MB.</FieldDescription>
          {fileError ? <FieldError id="finish-file-error">{fileError}</FieldError> : null}
        </Field>
        <Field data-invalid={assetsError ? true : undefined}>
          <FieldLabel htmlFor="finish-assets">Aset tambahan (opsional)</FieldLabel>
          <Textarea id="finish-assets" name="assets" rows={3} placeholder="Musik latar | Lisensi stok #7" aria-describedby={assetsError ? "finish-assets-hint finish-assets-error" : "finish-assets-hint"} {...(assetsError ? { "aria-invalid": true } : {})} />
          <FieldDescription id="finish-assets-hint">Satu aset per baris: nama | lisensi. Hanya aset di luar yang sudah ada di storyboard.</FieldDescription>
          {assetsError ? <FieldError id="finish-assets-error">{assetsError}</FieldError> : null}
        </Field>
        <FieldSet data-invalid={claimsError ? true : undefined}>
          <FieldLegend variant="label">Klaim disetujui tambahan (opsional)</FieldLegend>
          {claims === null ? <FieldDescription>Memuat klaim yang disetujui...</FieldDescription> : null}
          {claims?.length === 0 ? <FieldDescription>Brand ini belum punya klaim disetujui yang berlaku.</FieldDescription> : null}
          {claims?.map((c) => (
            <Field key={c.id} orientation="horizontal">
              <Checkbox id={`finish-claim-${c.id}`} name="claimId" value={String(c.id)} aria-describedby={claimsError ? "finish-claims-error" : undefined} {...(claimsError ? { "aria-invalid": true } : {})} />
              <FieldLabel htmlFor={`finish-claim-${c.id}`} className="font-normal">
                {c.versions[0]?.text}
              </FieldLabel>
            </Field>
          ))}
          <FieldDescription>Klaim yang diucapkan atau ditulis di video dan belum ada di storyboard. Harus berlaku untuk setiap SKU yang dipakai Shot-nya.</FieldDescription>
          {claimsError ? <FieldError id="finish-claims-error">{claimsError}</FieldError> : null}
        </FieldSet>
      </FieldGroup>
      {formError ? (
        <Alert variant="destructive">
          <AlertDescription>{formError}</AlertDescription>
        </Alert>
      ) : null}
      <Button type="submit" loading={fetcher.state !== "idle"} className="max-md:h-11">
        Unggah
      </Button>
    </fetcher.Form>
  );
}

const judged = (qc: NonNullable<VideoVersion["qc"]>) => finalAspects.filter((a) => qc.aspects[a.key]);

/** The whole review in one line: "7 aspek lulus oleh qc@..." or, with failures, which aspects failed. */
function summary(qc: NonNullable<VideoVersion["qc"]>): string {
  const all = judged(qc);
  const failed = all.filter((a) => qc.aspects[a.key] === "FAIL");
  const by = `oleh ${qc.reviewer ?? "Automated QC"}`;
  return failed.length ? `Gagal: ${failed.map((a) => a.label).join(", ")}. ${all.length - failed.length} dari ${all.length} aspek lulus, ${by}` : `${all.length} aspek lulus ${by}`;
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
          <FoldedGroup title={summary(qc)}>
            <DataList>
              {judged(qc).map((a) => (
                <DataListRow key={a.key} title={a.label} meta={qc.reasons?.[a.key]} trailing={<StatusBadge tone={qc.aspects[a.key] === "PASS" ? "pass" : "fail"}>{qc.aspects[a.key] === "PASS" ? "Lulus" : "Gagal"}</StatusBadge>} />
              ))}
            </DataList>
          </FoldedGroup>
          <DetailList
            items={[
              { label: "Aturan persetujuan Brand", value: `Versi ${qc.mandateVersion}` },
              ...(qc.notes ? [{ label: "Catatan", value: qc.notes }] : []),
            ]}
          />
          {!current?.packageable ? <p className="text-meta text-muted-foreground">Satu aspek yang gagal menahan Video Version ini: belum bisa masuk paket posting.</p> : null}
        </>
      ) : current ? (
        <p className="text-meta text-muted-foreground">{heldLine(current.qcHeld) ?? "QC Reviewer menilai video ini di Antrean QC. Sebelum lulus, Video Version belum bisa dikemas."}</p>
      ) : null}
      {ext ? (
        <>
          <DetailList
            items={[
              { label: "Resolusi berkas", value: `${ext.width}×${ext.height}` },
              { label: "Aset tambahan", value: ext.assets.length ? ext.assets.map((a) => `${a.label} (${a.license})`).join("; ") : "Tidak ada" },
              { label: "Klaim yang disetujui", value: ext.claims.length ? ext.claims.map((c) => c.text).join("; ") : "Tidak ada" },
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
