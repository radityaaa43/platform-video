import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/design-system/ui/empty";

/** What a list or page shows when it has nothing yet: say what will appear, and offer the next step when there is one. */
export function EmptyState({ title, description, action }: { title: string; description: React.ReactNode; action?: React.ReactNode }) {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle>{title}</EmptyTitle>
        <EmptyDescription>{description}</EmptyDescription>
      </EmptyHeader>
      {action}
    </Empty>
  );
}
