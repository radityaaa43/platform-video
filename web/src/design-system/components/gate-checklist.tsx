import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";

type Item = {
  key: string | number;
  text: React.ReactNode;
  /** An in-page link ("#shot-4") to where the person fixes it; leave it out for a condition about the whole page. */
  to?: string;
  /** Names the link's target: "Ke Shot 4". */
  toLabel?: string;
};

/** The conditions a lock or another gate is still waiting for, as a list a person can act on one by one. */
export function GateChecklist({ title, items }: { title: string; items: Item[] }) {
  return (
    <Alert variant="destructive" role="alert">
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription>
        <ul className="flex list-disc flex-col gap-1.5 pl-5">
          {items.map((item) => (
            <li key={item.key}>
              {item.text}
              {item.to ? (
                <>
                  {" "}
                  <a href={item.to} className="font-medium underline underline-offset-4 max-md:inline-block max-md:py-2">
                    {item.toLabel ?? "Buka"}
                  </a>
                </>
              ) : null}
            </li>
          ))}
        </ul>
      </AlertDescription>
    </Alert>
  );
}
