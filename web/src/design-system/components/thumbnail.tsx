import { Avatar, AvatarFallback, AvatarImage } from "@/design-system/ui/avatar";

/** A small square picture for a list row, such as a Character portrait or a SKU reference. The fallback shows while the picture is missing or loading. */
export function Thumbnail({ src, alt, fallback }: { src?: string; alt: string; fallback: React.ReactNode }) {
  return (
    <Avatar className="size-12 rounded-lg after:rounded-lg">
      {src ? <AvatarImage src={src} alt={alt} className="rounded-lg" /> : null}
      <AvatarFallback className="rounded-lg">{fallback}</AvatarFallback>
    </Avatar>
  );
}
