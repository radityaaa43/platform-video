import { ChevronLeftIcon } from "lucide-react";
import { Link } from "react-router";

import { cn } from "@/lib/utils";

type Props = {
  /** The page's one `h1`. */
  title: string;
  description?: React.ReactNode;
  /** A Monogram or logo shown before the title. */
  leading?: React.ReactNode;
  /** Buttons for the page's actions, right-aligned; the first one is the primary action. */
  actions?: React.ReactNode;
  /** Link to the parent page. Shown on phones only; from 768 px the breadcrumb does that job. */
  back?: { to: string; label: string };
  className?: string;
};

export function PageHeader({ title, description, leading, actions, back, className }: Props) {
  return (
    <header className={cn("flex flex-col gap-6", className)}>
      {back ? (
        <Link to={back.to} className="flex items-center gap-1.5 self-start text-sm font-medium text-muted-foreground hover:text-foreground md:hidden max-md:min-h-11">
          <ChevronLeftIcon className="size-4" aria-hidden="true" />
          {back.label}
        </Link>
      ) : null}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex min-w-0 items-center gap-4">
          {leading}
          <div className="flex min-w-0 flex-col gap-1.5">
            <h1 className="text-title break-words">{title}</h1>
            {description ? <p className="max-w-[70ch] text-pretty text-muted-foreground">{description}</p> : null}
          </div>
        </div>
        {actions ? <div className="flex flex-wrap gap-2">{actions}</div> : null}
      </div>
    </header>
  );
}
