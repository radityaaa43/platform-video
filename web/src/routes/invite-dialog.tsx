import { CheckIcon, CopyIcon, UserPlusIcon } from "lucide-react";
import { useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldContent, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { brandRoleHint, brandRoleLabel } from "@/messages";
import { SelectInMandate } from "@/routes/mandate-selection";

/** What the Brand route's action answers an invitation request with. */
export type InviteResult = { invited: { email: string; role: string; link: string } } | { error: string; field?: "email" | "role" };

/** A button that opens the invitation form; after the Invitation exists it shows the link once. */
export function InviteDialog({ roles, brandName, canManageMandate }: { roles: string[]; brandName: string; canManageMandate: boolean }) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button className="max-md:h-11">
            <UserPlusIcon data-icon="inline-start" />
            Undang orang
          </Button>
        }
      />
      <DialogContent>
        {/* Mounted only while open: every opening starts with an empty form and no link in memory. */}
        <InviteForm roles={roles} brandName={brandName} canManageMandate={canManageMandate} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

function InviteForm({ roles, brandName, canManageMandate, onDone }: { roles: string[]; brandName: string; canManageMandate: boolean; onDone: () => void }) {
  const fetcher = useFetcher<InviteResult>();
  const [selectedRole, setSelectedRole] = useState(roles.includes("editor") ? "editor" : (roles[0] ?? ""));
  const result = fetcher.data;
  if (result && "invited" in result) return <InviteLink {...result.invited} brandName={brandName} onDone={onDone} />;

  const submitting = fetcher.state !== "idle";
  const invalid = result && "error" in result ? result : undefined;
  return (
    <>
      <DialogHeader>
        <DialogTitle>Undang orang ke {brandName}</DialogTitle>
        <DialogDescription>Satu undangan memberi satu peran di Brand ini. Tautannya Anda kirim sendiri.</DialogDescription>
      </DialogHeader>
      {invalid && !invalid.field ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{invalid.error}</AlertDescription>
        </Alert>
      ) : null}
      <fetcher.Form method="post" noValidate className="flex flex-col gap-6">
        <input type="hidden" name="intent" value="invite" />
        <FieldGroup>
          <Field data-invalid={invalid?.field === "email" || undefined}>
            <FieldLabel htmlFor="invite-email">Email</FieldLabel>
            <Input
              id="invite-email"
              name="email"
              type="email"
              autoComplete="off"
              autoFocus
              className="max-md:h-11"
              {...(invalid?.field === "email" ? { "aria-invalid": true, "aria-describedby": "invite-email-error" } : {})}
            />
            {invalid?.field === "email" ? <FieldError id="invite-email-error">{invalid.error}</FieldError> : null}
          </Field>
          <FieldSet data-invalid={invalid?.field === "role" || undefined}>
            <FieldLegend variant="label">Peran</FieldLegend>
            <RadioGroup name="role" value={selectedRole} onValueChange={(v) => setSelectedRole(String(v))} aria-label="Peran">
              {roles.map((role) => (
                <Field key={role} orientation="horizontal">
                  <RadioGroupItem id={`role-${role}`} value={role} aria-describedby={`role-${role}-hint`} />
                  <FieldContent>
                    <FieldLabel htmlFor={`role-${role}`}>{brandRoleLabel[role] ?? role}</FieldLabel>
                    <FieldDescription id={`role-${role}-hint`}>{brandRoleHint[role]}</FieldDescription>
                  </FieldContent>
                </Field>
              ))}
            </RadioGroup>
            {invalid?.field === "role" ? <FieldError>{invalid.error}</FieldError> : null}
          </FieldSet>
          <SelectInMandate id="invite-select" role={selectedRole} canManage={canManageMandate} invited />
        </FieldGroup>
        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
          <Button type="submit" loading={submitting} className="max-md:h-11">
            Buat undangan
          </Button>
        </div>
      </fetcher.Form>
    </>
  );
}

function InviteLink({ email, role, link, brandName, onDone }: { email: string; role: string; link: string; brandName: string; onDone: () => void }) {
  const [copied, setCopied] = useState(false);
  return (
    <>
      <DialogHeader>
        <DialogTitle>Undangan siap dikirim</DialogTitle>
        <DialogDescription>
          {email} diundang ke {brandName} sebagai {brandRoleLabel[role] ?? role}. Undangan berlaku 48 jam.
        </DialogDescription>
      </DialogHeader>
      <Alert role="status">
        <AlertTitle>Tautan ini hanya tampil sekali</AlertTitle>
        <AlertDescription>Salin sekarang dan kirim kepada penerima. Setelah dialog ditutup, tautan tidak bisa dilihat lagi.</AlertDescription>
      </Alert>
      <Field>
        <FieldLabel htmlFor="invite-link">Tautan undangan</FieldLabel>
        <Input id="invite-link" readOnly value={link} onFocus={(e) => e.currentTarget.select()} className="max-md:h-11" />
      </Field>
      <DialogFooter>
        {/* The link shows once, so copying is the main action until it is done. */}
        <Button variant={copied ? "default" : "outline"} className="max-md:h-11" onClick={onDone}>
          Selesai
        </Button>
        <Button
          variant={copied ? "outline" : "default"}
          className="max-md:h-11"
          onClick={() => {
            void navigator.clipboard.writeText(link).then(() => setCopied(true));
          }}
        >
          {copied ? <CheckIcon data-icon="inline-start" /> : <CopyIcon data-icon="inline-start" />}
          {copied ? "Tautan tersalin" : "Salin tautan"}
        </Button>
      </DialogFooter>
    </>
  );
}
