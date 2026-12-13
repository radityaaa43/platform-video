import { useToast } from "@/lib/toast";

/** Shows the message of `toast()` from lib/toast. Mounted once, by the AppShell, so screen readers hear it politely. */
export function ToastRegion() {
  const message = useToast();
  return (
    <div role="status" className="pointer-events-none fixed bottom-6 left-1/2 z-[60] -translate-x-1/2">
      {message ? (
        <span className="block max-w-[calc(100vw-1.5rem)] rounded-[0.625rem] bg-foreground px-4 py-2.5 text-[0.84rem] font-semibold text-background shadow-overlay">{message}</span>
      ) : null}
    </div>
  );
}
