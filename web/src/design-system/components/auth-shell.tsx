import { StudioMark } from "@/design-system/components/studio-mark";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/design-system/ui/card";

/** Centered single-card frame for the signed-out pages. */
export function AuthShell(props: { title: string; description?: string; children: React.ReactNode }) {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-8 p-4">
      <title>{`${props.title}, Studio`}</title>
      <StudioMark />
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>
            <h1 className="text-xl font-bold tracking-tight">{props.title}</h1>
          </CardTitle>
          {props.description ? <CardDescription>{props.description}</CardDescription> : null}
        </CardHeader>
        <CardContent className="flex flex-col gap-4">{props.children}</CardContent>
      </Card>
    </main>
  );
}
