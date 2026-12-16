import { ClapperboardIcon } from "lucide-react";
import { Spinner } from "@/design-system/ui/spinner";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { cn } from "@/lib/utils";

/**
 * A vertical (9:16) video with the browser's own controls and its subtitles. Without `src` it holds the place of the
 * video with `placeholder` instead, and a spinner while `busy`. Keep one player on a page: it loads only the metadata.
 * `poster` is the frame shown before play; without one (older videos, a failed extraction) a muted clapperboard holds the place.
 * `onPlay` fires when playback starts; `autoPlay` starts it when the player appears after a click.
 */
export function VideoPlayer({
  src,
  poster,
  captions,
  label,
  busy,
  placeholder,
  autoPlay,
  onPlay,
  className,
}: {
  src?: string;
  poster?: string;
  captions?: string;
  label: string;
  busy?: boolean;
  placeholder?: string;
  autoPlay?: boolean;
  onPlay?: () => void;
  className?: string;
}) {
  return (
    <AspectRatio ratio={9 / 16} className={cn("w-full overflow-hidden rounded-container", src && poster ? "bg-black" : "bg-muted", className)}>
      {src ? (
        <>
          {poster ? null : <ClapperboardIcon aria-hidden="true" className="absolute left-1/2 top-1/2 size-8 -translate-x-1/2 -translate-y-1/2 text-muted-foreground" />}
          <video key={src} controls playsInline preload="metadata" poster={poster} autoPlay={autoPlay} onPlay={onPlay} aria-label={label} className="absolute inset-0 size-full object-contain">
            <source src={src} type="video/mp4" />
            {captions ? <track kind="captions" src={captions} srcLang="id" label="Indonesia" default /> : null}
          </video>
        </>
      ) : (
        <div role={busy ? "status" : undefined} className="absolute inset-0 flex flex-col items-center justify-center gap-3 p-4 text-center text-meta text-muted-foreground">
          {busy ? <Spinner aria-hidden="true" role="presentation" /> : null}
          {placeholder}
        </div>
      )}
    </AspectRatio>
  );
}
