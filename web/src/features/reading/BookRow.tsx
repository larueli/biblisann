import { Link } from "@tanstack/react-router";
import { muted } from "../../app/ui";
import { Cover } from "../library/Cover";

export interface ReadBook {
  work_id: string;
  title: string;
  authors: string[];
  instance_id?: string;
  cover_id?: string;
}

/** A book in a reading list. It opens a copy's page, when there is still one the reader may see. */
export function BookRow({ book, note }: { book: ReadBook; note?: string }) {
  const content = (
    <>
      <Cover
        book={{
          id: book.instance_id ?? book.work_id,
          title: book.title,
          src: book.cover_id ? `/v1/covers/${book.cover_id}?thumb=1` : undefined,
        }}
        className="h-24 w-16 shrink-0"
      />
      <span className="flex min-w-0 flex-col">
        <span className="line-clamp-2 font-display text-lg leading-snug">{book.title}</span>
        <span className={`${muted} truncate`}>{book.authors.join(", ")}</span>
        {note && <span className={muted}>{note}</span>}
      </span>
    </>
  );
  const shape = "flex items-center gap-3 rounded-xl border border-line bg-surface p-3";
  return book.instance_id ? (
    <Link to="/book/$instanceId" params={{ instanceId: book.instance_id }} className={shape}>
      {content}
    </Link>
  ) : (
    <div className={shape}>{content}</div>
  );
}
