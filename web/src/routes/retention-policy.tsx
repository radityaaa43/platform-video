import { useEffect } from "react";
import { useFetcher } from "react-router";

import { DetailList } from "@/design-system/components/detail-list";
import { Section } from "@/design-system/components/section";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { toast } from "@/design-system/ui/sonner";
import { formatDeadline } from "@/routes/campaign-form";
import type { RetentionPolicyField, RetentionPolicyResult } from "@/routes/retention-policy-form";

type Policy = { contractEndDate: string | null; retentionMonths: number | null };

/** The Client's Retention Policy: a form for an Agency Admin, read-only text for everyone else who can see the Client. */
export function RetentionPolicy({ policy, canEdit }: { policy: Policy; canEdit: boolean }) {
  return (
    <Section title="Retention Policy">
      {canEdit ? (
        <RetentionPolicyForm policy={policy} />
      ) : (
        <DetailList
          items={[
            { label: "Tanggal akhir kontrak", value: policy.contractEndDate ? formatDeadline(policy.contractEndDate) : "Belum diisi" },
            { label: "Masa simpan", value: policy.retentionMonths ? `${policy.retentionMonths} bulan` : "Belum diisi" },
          ]}
        />
      )}
    </Section>
  );
}

function RetentionPolicyForm({ policy }: { policy: Policy }) {
  const fetcher = useFetcher<RetentionPolicyResult>();
  const submitting = fetcher.state !== "idle";
  const errors = fetcher.data && "errors" in fetcher.data ? fetcher.data.errors : {};
  const saved = fetcher.state === "idle" && fetcher.data !== undefined && "ok" in fetcher.data;
  useEffect(() => {
    if (saved) toast("Retention Policy tersimpan.");
  }, [saved]);
  const bad = (f: RetentionPolicyField) => (errors[f] ? ({ "aria-invalid": true, "aria-describedby": `retention-${f}-error` } as const) : {});
  const message = (f: RetentionPolicyField) => (errors[f] ? <FieldError id={`retention-${f}-error`}>{errors[f]}</FieldError> : null);
  return (
    // Keyed by the saved values, so the inputs follow the Client after a save.
    <fetcher.Form key={`${policy.contractEndDate}|${policy.retentionMonths}`} method="post" noValidate className="flex max-w-xl flex-col gap-6">
      <input type="hidden" name="intent" value="retention" />
      {errors.form ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{errors.form}</AlertDescription>
        </Alert>
      ) : null}
      <FieldGroup>
        <Field data-invalid={errors.contractEndDate ? true : undefined}>
          <FieldLabel htmlFor="retention-contract-end-date">Tanggal akhir kontrak</FieldLabel>
          <Input id="retention-contract-end-date" name="contractEndDate" type="date" defaultValue={policy.contractEndDate ?? ""} className="max-md:h-11" {...bad("contractEndDate")} />
          {message("contractEndDate")}
        </Field>
        <Field data-invalid={errors.retentionMonths ? true : undefined}>
          <FieldLabel htmlFor="retention-months">Masa simpan (bulan)</FieldLabel>
          <Input id="retention-months" name="retentionMonths" type="number" inputMode="numeric" min={1} step={1} defaultValue={policy.retentionMonths ?? ""} className="max-md:h-11" {...bad("retentionMonths")} />
          <FieldDescription>Kosongkan kolom untuk menghapus nilainya. Keduanya boleh kosong.</FieldDescription>
          {message("retentionMonths")}
        </Field>
      </FieldGroup>
      <div>
        <Button type="submit" loading={submitting} className="max-md:h-11">
          Simpan Retention Policy
        </Button>
      </div>
    </fetcher.Form>
  );
}
