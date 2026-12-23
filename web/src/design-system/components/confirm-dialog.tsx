import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";

/**
 * A second look before an action that cannot be undone, such as a lock: the title asks, `description` says what changes for good and
 * `children` list what follows. Confirming closes it and runs `onConfirm`; the caller shows how that went next to the trigger.
 */
export function ConfirmDialog({
  open,
  onOpenChange,
  onOpenChangeComplete,
  trigger,
  title,
  description,
  children,
  confirmLabel,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Runs once the dialog has faded in or out; after closing, the focus is on its way back to the trigger. */
  onOpenChangeComplete?: (open: boolean) => void;
  /** Left out when something other than a button opens it. */
  trigger?: React.ReactElement;
  title: string;
  description: React.ReactNode;
  children?: React.ReactNode;
  confirmLabel: string;
  onConfirm: () => void;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange} onOpenChangeComplete={onOpenChangeComplete}>
      {trigger ? <DialogTrigger render={trigger} /> : null}
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {children}
        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
          <Button
            className="max-md:h-11"
            onClick={() => {
              onConfirm();
              onOpenChange(false);
            }}
          >
            {confirmLabel}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
