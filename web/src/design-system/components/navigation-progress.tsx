import { useEffect, useState } from "react";
import { useNavigation } from "react-router";
import { cn } from "cn";

type Props = {
  /** Overrides the router's state; for the design-system page, which has no navigation to show. */
  pending?: boolean;
  /** Milliseconds a navigation must last before the bar shows, so a fast page never flashes it. */
  delay?: number;
  className?: string;
};

/** A thin bar across the top of the window while a navigation loads. With reduced motion it is a still bar, not a moving one. */
export function NavigationProgress({ pending, delay = 150, className }: Props) {
  const navigating = useNavigation().state !== "idle";
  const busy = pending ?? navigating;
  const [late, setLate] = useState(false);
  useEffect(() => {
    if (!busy) return;
    const timer = setTimeout(() => setLate(true), delay);
    return () => {
      clearTimeout(timer);
      setLate(false);
    };
  }, [busy, delay]);
  if (!late) return null;
  return (
    <div
      role="progressbar"
      aria-busy="true"
      aria-label="Memuat halaman"
      className={cn("pointer-events-none fixed inset-x-0 top-0 z-[100] h-[3px] overflow-hidden bg-primary/25", className)}
    >
      <div className="h-full w-full bg-primary motion-safe:w-1/3 motion-safe:animate-nav-progress" />
    </div>
  );
}
