import { InfoIcon, TriangleAlertIcon } from "lucide-react";
import { useRouteLoaderData } from "react-router";

import type { components } from "@/api/schema";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@/design-system/ui/field";
import { useBrandRoles } from "@/lib/brand-roles";
import { brandRoleLabel } from "@/messages";
import type { appLoader } from "@/routes/app-layout";

export type BrandMandate = components["schemas"]["BrandMandate"];
/** The two roles that act only when the Brand Mandate also selects the person. */
type MandateRole = "brand_approver" | "publisher";

/** The roles that need someone selected in the mandate in force but have nobody: a Brand Approver only while Approval is required. */
export function missingSelections({ version, canManage, candidates }: BrandMandate): MandateRole[] {
  // Only the Account Manager gets the candidates: a selected person who is not one lost the role or was disabled, and cannot act.
  const nobody = (selected: { id: number }[], active: { id: number }[]) => !selected.some((p) => !canManage || active.some((c) => c.id === p.id));
  const missing: MandateRole[] = [];
  if (version.approvalAndQcRequired && nobody(version.brandApprovers, candidates.brandApprovers)) missing.push("brand_approver");
  if (nobody(version.publishers, candidates.publishers)) missing.push("publisher");
  return missing;
}

/** Warns that a role has nobody selected, what that stops, and what to do about it. */
export function MissingSelectionWarning({ role, mandate }: { role: MandateRole; mandate: BrandMandate }) {
  return (
    <Alert role="status">
      <TriangleAlertIcon />
      <AlertTitle>Belum ada {brandRoleLabel[role]} yang dipilih</AlertTitle>
      <AlertDescription>
        {role === "brand_approver"
          ? "Persetujuan Brand wajib, jadi paket posting yang sudah diajukan tertahan sampai ada yang menyetujui."
          : `Hanya Account Manager yang bisa menjadwalkan posting, mencoba ulang pengiriman, dan menutup tugas "Posting harus diturunkan".${mandate.version.autoPublication ? " Fitur Terbitkan otomatis tetap berjalan." : ""}`}{" "}
        {mandate.canManage ? 'Pilih orangnya di bagian "Orang yang berwenang" di halaman ini.' : contactText(mandate.accountManagers)}
      </AlertDescription>
    </Alert>
  );
}

const contactText = (accountManagers: string[]) =>
  accountManagers.length > 0 ? `Hubungi Account Manager Brand ini: ${accountManagers.join(", ")}.` : "Hubungi Agency Admin, karena Brand ini belum punya Account Manager.";

/** Whether the signed-in person holds the role on the Brand while the mandate in force does not select them; false when it could not be read. */
export function useUnselected(brandId: number, role: MandateRole, mandate: BrandMandate | undefined): boolean {
  const me = useRouteLoaderData<typeof appLoader>("app")?.user.email;
  const holds = useBrandRoles(brandId).includes(role);
  if (!mandate || !holds) return false;
  return !mandate.version[role === "publisher" ? "publishers" : "brandApprovers"].some((p) => p.email === me);
}

/** Tells a person why they cannot act in their role yet, and whom to ask. */
export function UnselectedNotice({ role, accountManagers }: { role: MandateRole; accountManagers: string[] }) {
  return (
    <Alert role="status">
      <InfoIcon />
      <AlertTitle>Anda belum dipilih sebagai {brandRoleLabel[role]}</AlertTitle>
      <AlertDescription className="break-words">
        Aturan persetujuan Brand belum mencantumkan Anda, jadi Anda belum bisa {role === "publisher" ? "menjadwalkan atau menayangkan" : "menyetujui atau meminta revisi"} paket posting.{" "}
        {contactText(accountManagers)}
      </AlertDescription>
    </Alert>
  );
}

/**
 * The offer, in a form that gives a role, to also select the person in the Brand Mandate. It posts `selectInMandate` and starts
 * unticked: nobody is selected without a deliberate choice. Shown for the two roles that need it, to whoever may manage the mandate.
 */
export function SelectInMandate({ id, role, canManage, invited = false }: { id: string; role: string; canManage: boolean; invited?: boolean }) {
  if (!canManage || (role !== "brand_approver" && role !== "publisher")) return null;
  return (
    <Field key={role} orientation="horizontal">
      <Checkbox id={id} name="selectInMandate" aria-describedby={`${id}-hint`} />
      <FieldContent>
        <FieldLabel htmlFor={id}>Pilih juga di Aturan persetujuan Brand</FieldLabel>
        <FieldDescription id={`${id}-hint`}>
          Tanpa ini, orang ini belum bisa {role === "publisher" ? "menjadwalkan posting" : "memberi keputusan"}, kecuali sudah tercantum di sana. Pilihan ini tersimpan sebagai versi baru{invited ? " setelah undangan diterima" : ""}.
        </FieldDescription>
      </FieldContent>
    </Field>
  );
}
