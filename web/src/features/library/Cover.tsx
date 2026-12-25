import { spine, spineColor } from "../shelves/spine";

/**
 * A book's cover, or, without one, a drawn cover in the colour its spine has on the shelves. The
 * title is painted through CSS: it is already written next to the cover.
 */
export function Cover({ book }: { book: { id: string; title: string; cover_id?: string } }) {
  const size = "h-24 w-16 shrink-0 rounded-sm shadow-sm";
  if (book.cover_id) {
    return (
      <img
        src={`/v1/covers/${book.cover_id}?thumb=1`}
        alt=""
        loading="lazy"
        className={`${size} object-cover`}
      />
    );
  }
  const { hue } = spine(book.id, book.title, undefined);
  return (
    <div
      aria-hidden="true"
      data-title={book.title}
      data-hue={hue}
      style={{ background: spineColor(hue) }}
      className={`${size} overflow-hidden border-l-4 border-black/25 p-1 font-display text-[10px] leading-tight text-white after:line-clamp-5 after:content-[attr(data-title)]`}
    />
  );
}
