import { useId, useState } from "react";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/design-system/ui/dialog";
import { Field, FieldGroup, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";
import { Spinner } from "@/design-system/ui/spinner";

/**
 * A confirmation for something that cannot be undone: it names the item, says what will happen (`description`, then `children`
 * for the details) and enables the destructive button only once the exact `name` is typed. The caller opens it with `open` and
 * does the work in `onConfirm`; `pending` and `error` show how that went. Typing is case-sensitive: a near match does not count.
 */
export function TypedConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  children,
  name,
  confirmLabel,
  pending,
  error,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: React.ReactNode;
  children?: React.ReactNode;
  /** The exact text that confirms. Leave it empty while it is still loading: the button stays disabled. */
  name: string;
  confirmLabel: string;
  pending?: boolean;
  error?: string;
  onConfirm: (typed: string) => void;
}) {
  const [typed, setTyped] = useState("");
  const inputId = useId();
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) setTyped("");
        onOpenChange(next);
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (name && typed === name && !pending) onConfirm(typed);
          }}
        >
          {children}
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={inputId}>{name ? `Ketik "${name}" untuk mengonfirmasi` : "Ketik nama untuk mengonfirmasi"}</FieldLabel>
              <Input id={inputId} value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" spellCheck={false} disabled={!name} />
            </Field>
          </FieldGroup>
          {error ? (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" className="max-md:h-11" onClick={() => onOpenChange(false)}>
              Batal
            </Button>
            <Button type="submit" variant="destructive" className="max-md:h-11" disabled={!name || typed !== name || pending}>
              {pending ? <Spinner data-icon="inline-start" /> : null}
              {confirmLabel}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
