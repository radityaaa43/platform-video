import { ChevronRightIcon } from "lucide-react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/design-system/ui/collapsible";

/** Material that is still reachable but should not lead, such as older versions: closed until a reader opens it. Put the count in the title. */
export function FoldedGroup({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <Collapsible className="flex flex-col gap-4">
      <h3 className="text-sm font-medium">
        <CollapsibleTrigger className="group flex min-h-11 items-center gap-2 rounded-md text-left md:min-h-9">
          <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground transition-transform group-data-[panel-open]:rotate-90" aria-hidden="true" />
          {title}
        </CollapsibleTrigger>
      </h3>
      <CollapsibleContent className="flex flex-col gap-10">{children}</CollapsibleContent>
    </Collapsible>
  );
}
