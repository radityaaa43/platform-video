import { ShieldCheckIcon, UserCheckIcon, XIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Badge } from "@/design-system/ui/badge";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Field, FieldContent, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";
import { Spinner } from "@/design-system/ui/spinner";
import { brandRoleHint, brandRoleLabel } from "@/messages";
import { SelectInMandate } from "@/routes/mandate-selection";

/** What the Brand route's action answers a grant, self-assignment or revoke with. */
export type AssignResult = { ok: true } | { error: string; field?: "email" | "role" };

type Props = {
  roles: string[];
  brandName: string;
  /** The Brand route's path when the dialog sits outside that route (the sidebar); otherwise the form posts to the page it is on. */
  action?: string;
  /** Whether the giver may change the Brand Mandate, and so also select the person there. */
  canManageMandate?: boolean;
  /** Set by a caller that opens the dialog itself (from a menu item): no trigger button is drawn. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
} & ({ self?: undefined } | { self: { email: string } });

/**
 * A button that opens a form giving a role on the Brand to an existing account, or, with `self`, to the signed-in
 * Agency Admin. The request is the Brand route's action; the server applies the same authority rules as an Invitation.
 */
export function AssignmentDialog({ roles, brandName, action, canManageMandate = false, self, open: controlledOpen, onOpenChange }: Props) {
  const [ownOpen, setOwnOpen] = useState(false);
  const open = controlledOpen ?? ownOpen;
  const setOpen = onOpenChange ?? setOwnOpen;
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      {controlledOpen === undefined ? (
        <DialogTrigger
          render={
            <Button variant="outline" className="max-md:h-11">
              {self ? <ShieldCheckIcon data-icon="inline-start" /> : <UserCheckIcon data-icon="inline-start" />}
              {self ? "Tetapkan diri saya" : "Beri akses"}
            </Button>
          }
        />
      ) : null}
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{self ? `Tetapkan diri Anda ke ${brandName}` : `Beri akses ke ${brandName}`}</DialogTitle>
          <DialogDescription>
            {self
              ? "Agency Admin tidak otomatis melihat material Brand. Pilih peran agar Anda bisa membukanya. Penetapan ini tercatat di jejak audit."
              : "Tambahkan satu peran di Brand ini untuk akun yang sudah ada. Berlaku pada permintaan berikutnya orang tersebut."}
          </DialogDescription>
        </DialogHeader>
        {/* Mounted only while open: every opening starts with an empty form. */}
        <AssignmentForm roles={roles} self={self} action={action} canManageMandate={canManageMandate} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

function AssignmentForm({ roles, self, action, canManageMandate, onDone }: { roles: string[]; self?: { email: string }; action?: string; canManageMandate: boolean; onDone: () => void }) {
  const fetcher = useFetcher<AssignResult>();
  const [selectedRole, setSelectedRole] = useState(roles.includes("editor") ? "editor" : (roles[0] ?? ""));
  const submitting = fetcher.state !== "idle";
  const result = fetcher.data && "error" in fetcher.data ? fetcher.data : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <>
      {result && !result.field ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{result.error}</AlertDescription>
        </Alert>
      ) : null}
      <fetcher.Form method="post" action={action} noValidate className="flex flex-col gap-6">
        <input type="hidden" name="intent" value="grant" />
        <FieldGroup>
          {self ? (
            <input type="hidden" name="email" value={self.email} />
          ) : (
            <Field data-invalid={result?.field === "email" || undefined}>
              <FieldLabel htmlFor="assign-email">Email akun</FieldLabel>
              <Input
                id="assign-email"
                name="email"
                type="email"
                autoComplete="off"
                autoFocus
                className="max-md:h-11"
                {...(result?.field === "email" ? { "aria-invalid": true, "aria-describedby": "assign-email-error" } : {})}
              />
              {result?.field === "email" ? <FieldError id="assign-email-error">{result.error}</FieldError> : null}
            </Field>
          )}
          <FieldSet data-invalid={result?.field === "role" || undefined}>
            <FieldLegend variant="label">Peran</FieldLegend>
            <RadioGroup name="role" value={selectedRole} onValueChange={(v) => setSelectedRole(String(v))} aria-label="Peran">
              {roles.map((role) => (
                <Field key={role} orientation="horizontal">
                  <RadioGroupItem id={`assign-role-${role}`} value={role} aria-describedby={`assign-role-${role}-hint`} />
                  <FieldContent>
                    <FieldLabel htmlFor={`assign-role-${role}`}>{brandRoleLabel[role] ?? role}</FieldLabel>
                    <FieldDescription id={`assign-role-${role}-hint`}>{brandRoleHint[role]}</FieldDescription>
                  </FieldContent>
                </Field>
              ))}
            </RadioGroup>
            {result?.field === "role" ? <FieldError>{result.error}</FieldError> : null}
          </FieldSet>
          <SelectInMandate id="assign-select" role={selectedRole} canManage={canManageMandate} />
        </FieldGroup>
        <Button type="submit" loading={submitting} className="max-md:h-11">
          {self ? "Tetapkan diri saya" : "Beri akses"}
        </Button>
      </fetcher.Form>
    </>
  );
}

/** One role of a member. With `revocable`, a button takes it away; the next request of that person on the Brand is refused. */
export function RoleChip({ userId, email, role, revocable }: { userId: number; email: string; role: string; revocable: boolean }) {
  const fetcher = useFetcher<AssignResult>();
  const label = brandRoleLabel[role] ?? role;
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  return (
    <span className="inline-flex flex-col items-start gap-1">
      <Badge variant="secondary" className={revocable ? "h-6 pr-0.5" : "h-6"}>
        {label}
        {revocable ? (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={fetcher.state !== "idle"}
            aria-label={`Cabut peran ${label} dari ${email}`}
            className="rounded-full"
            onClick={() => void fetcher.submit({ intent: "unassign", userId, role }, { method: "post" })}
          >
            {fetcher.state !== "idle" ? <Spinner /> : <XIcon />}
          </Button>
        ) : null}
      </Badge>
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
    </span>
  );
}
