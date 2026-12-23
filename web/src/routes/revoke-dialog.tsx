import { useEffect, useState } from "react";
import { useFetcher } from "react-router";

import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { Spinner } from "@/design-system/ui/spinner";
import type { RightsResult } from "@/routes/rights-format";

type Props = {
  title: string;
  description: string;
  confirmLabel: string;
  /** Form fields that tell the route action what to revoke or cancel. */
  hidden: Record<string, string>;
  /** Leave it out once there is nothing left to confirm: the dialog stays mounted, so a refusal can still be read. */
  trigger?: React.ReactElement;
  cancelLabel?: string;
};

/** A button that asks for confirmation, then posts the revocation or cancellation to the current route's action. */
export function RevokeDialog({ trigger, ...form }: Props) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      {trigger ? <DialogTrigger render={trigger} /> : null}
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{form.title}</DialogTitle>
          <DialogDescription>{form.description}</DialogDescription>
        </DialogHeader>
        <RevokeForm {...form} onDone={() => setOpen(false)} onCancel={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  );
}

// Mounted only while the dialog is open, so each opening starts with a fresh fetcher.
function RevokeForm({ confirmLabel, cancelLabel = "Batal", hidden, onDone, onCancel }: Pick<Props, "confirmLabel" | "cancelLabel" | "hidden"> & { onDone: () => void; onCancel: () => void }) {
  const fetcher = useFetcher<RightsResult>();
  const submitting = fetcher.state !== "idle";
  const error = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const done = fetcher.state === "idle" && fetcher.data && "ok" in fetcher.data;
  useEffect(() => {
    if (done) onDone();
  }, [done, onDone]);
  return (
    <fetcher.Form method="post" className="flex flex-col gap-4">
      {Object.entries(hidden).map(([name, value]) => (
        <input key={name} type="hidden" name={name} value={value} />
      ))}
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <DialogFooter>
        <Button type="button" variant="outline" className="max-md:h-11" onClick={onCancel}>
          {cancelLabel}
        </Button>
        <Button type="submit" variant="destructive" disabled={submitting} className="max-md:h-11">
          {submitting ? <Spinner data-icon="inline-start" /> : null}
          {confirmLabel}
        </Button>
      </DialogFooter>
    </fetcher.Form>
  );
}
