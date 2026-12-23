import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { Alert, AlertDescription } from "@/design-system/ui/alert";

export type ReviewReference = {
  name: string;
  /** What it is and which version, such as "Character versi 2". */
  meta: string;
  /** Leave it out when the file cannot be opened: the tile keeps its place and says so. */
  src?: string;
  media: "image" | "video";
};

/**
 * One video under review, as large as the window allows, with its `facts`, what it must match and the review (`children`)
 * beside it. The video stays in view while the review scrolls; the references sit right above the review, so a reviewer
 * compares them with the video while judging. In a narrow pane everything stacks in that order.
 */
export function ReviewPane({ media, facts, references, children }: { media: React.ReactNode; facts?: React.ReactNode; references: ReviewReference[]; children: React.ReactNode }) {
  return (
    <div className="@container">
      <div className="grid items-start gap-6 @xl:grid-cols-[minmax(0,11fr)_minmax(0,9fr)]">
        {/* 9:16 of the working panel's height, so the whole frame and its controls fit without scrolling. */}
        <div className="w-full max-w-[min(26rem,calc((100svh-8rem)*9/16))] @xl:sticky @xl:top-6">{media}</div>
        <div className="flex min-w-0 flex-col gap-5">
          {facts}
          <ul aria-label="Referensi pembanding" className="grid grid-cols-2 gap-4">
            {references.map((r) => (
              <li key={`${r.meta}-${r.name}`} className="flex min-w-0 flex-col gap-2">
                <AspectRatio ratio={3 / 4} className="overflow-hidden rounded-container bg-muted">
                  {!r.src ? (
                    <span className="absolute inset-0 grid place-items-center p-3 text-center text-meta text-muted-foreground">Berkas tidak tersedia</span>
                  ) : r.media === "video" ? (
                    <video src={r.src} controls playsInline preload="metadata" aria-label={`${r.name}, ${r.meta}`} className="absolute inset-0 size-full object-contain" />
                  ) : (
                    <img src={r.src} alt={`${r.name}, ${r.meta}`} className="absolute inset-0 size-full object-contain" />
                  )}
                </AspectRatio>
                <span className="flex min-w-0 flex-col">
                  <span className="font-semibold break-words">{r.name}</span>
                  <span className="text-meta text-muted-foreground">{r.meta}</span>
                </span>
              </li>
            ))}
          </ul>
          {children}
        </div>
      </div>
    </div>
  );
}

/** The verdict so far and the save button, kept at the bottom of the window while the form above it is filled in. Put it last in the form. */
export function ReviewActions({ verdict, error, children }: { verdict: string; error?: string; children: React.ReactNode }) {
  return (
    <div data-slot="review-actions" className="sticky bottom-0 z-10 flex flex-col gap-3 border-t bg-background py-3">
      {error ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p role="status" className="min-w-0 flex-1 basis-32 text-sm">
          {verdict}
        </p>
        {children}
      </div>
    </div>
  );
}
