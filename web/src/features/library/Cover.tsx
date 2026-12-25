import { cn } from "../../lib/utils";
import { spine, spineColor } from "../shelves/spine";

/**
 * A book's cover, or, without one, a drawn cover in the colour its spine has on the shelves. The
 * title is painted through CSS: it is already written next to the cover.
 */
export function Cover({
  book,
  className,
}: {
  book: { id: string; title: string; src?: string | undefined };
  className: string;
}) {
  const shape = cn("rounded-sm shadow-sm", className);
  if (book.src) {
    return <img src={book.src} alt="" loading="lazy" className={cn(shape, "object-cover")} />;
  }
  const { hue } = spine(book.id, book.title, undefined);
  return (
    <div
      aria-hidden="true"
      data-title={book.title}
      data-hue={hue}
      style={{ background: spineColor(hue) }}
      className={cn(
        shape,
        "overflow-hidden border-l-4 border-black/25 p-1.5 font-display text-xs leading-tight text-white after:line-clamp-5 after:content-[attr(data-title)]",
      )}
    />
  );
}
