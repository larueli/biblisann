import { useMutation, useQuery } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import { field, primary, secondary } from "../../app/ui";
import { authorNames } from "../../lib/authors";
import { normalizeIsbn } from "../../lib/isbn";
import { indented, orderPlaces } from "../shelves/placeTree";
import { CoverLines } from "./cover/CoverLines";

/** A book typed by hand, for one without a barcode or that no source knows. */
export function TypeABook({
  libraryId,
  isbn: known,
  placeId,
  onAdded,
}: {
  libraryId: string;
  isbn?: string | undefined;
  placeId?: string | undefined;
  onAdded: (title: string) => void;
}) {
  const { t } = useTranslation();
  const [title, setTitle] = useState("");
  const [authors, setAuthors] = useState("");
  const [isbn, setIsbn] = useState(known ?? "");
  const [place, setPlace] = useState(placeId ?? "");
  const [badIsbn, setBadIsbn] = useState(false);
  // Sending the same book again, after a lost answer, must not add it twice.
  const sent = useRef({ book: "", key: "" });
  const places = useQuery({
    queryKey: ["places", libraryId],
    queryFn: async () => {
      const { data } = await api.GET("/v1/libraries/{id}/places", {
        params: { path: { id: libraryId } },
      });
      if (!data) throw new Error("places failed");
      return data;
    },
  });

  const add = useMutation({
    mutationFn: async (another: boolean) => {
      const body = {
        title: title.trim(),
        authors: authorNames(authors),
        ...(isbn.trim() ? { isbn: isbn.trim() } : {}),
        ...(place ? { place_id: place } : {}),
        checked: true,
        ...(another ? { allow_duplicate: true } : {}),
      };
      const book = JSON.stringify(body);
      if (book !== sent.current.book) sent.current = { book, key: crypto.randomUUID() };
      const { data, error } = await api.POST("/v1/libraries/{id}/books", {
        params: { path: { id: libraryId }, header: { "Idempotency-Key": sent.current.key } },
        body,
      });
      if (!data) throw new Error(problemMessage(error));
      return data.status;
    },
    onSuccess: (status) => {
      if (status === "added") onAdded(title.trim());
    },
  });

  const submit = (another: boolean) => {
    const wrong = isbn.trim() !== "" && !normalizeIsbn(isbn);
    setBadIsbn(wrong);
    if (!wrong) add.mutate(another);
  };
  const changed = (set: (v: string) => void) => (e: { target: { value: string } }) => {
    set(e.target.value);
    add.reset();
  };
  const label = "flex flex-col gap-1 text-sm";
  const titleLine = (line: string) => {
    setTitle((now) => (now.trim() ? `${now.trim()} ${line}` : line));
    add.reset();
  };
  // A name is often printed over two lines: only a full name starts the next one.
  const authorLine = (line: string) => {
    setAuthors((now) => {
      const before = now.trim();
      const last = authorNames(before).at(-1) ?? "";
      if (!before) return line;
      return `${before}${last.includes(" ") ? ", " : " "}${line}`;
    });
    add.reset();
  };

  return (
    <form
      className="flex flex-col gap-3 rounded-xl border border-line bg-surface p-4"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        submit(false);
      }}
    >
      <CoverLines onTitle={titleLine} onAuthor={authorLine} />
      <label className={label}>
        {t("scan.bookTitle")}
        <input className={field} required value={title} onChange={changed(setTitle)} />
      </label>
      <label className={label}>
        {t("scan.authors")}
        <input className={field} required value={authors} onChange={changed(setAuthors)} />
      </label>
      <label className={label}>
        {t("scan.isbnOptional")}
        <input className={field} inputMode="numeric" value={isbn} onChange={changed(setIsbn)} />
      </label>
      <label className={label}>
        {t("scan.place")}
        <select className={field} value={place} onChange={changed(setPlace)}>
          <option value="">{t("shelves.unplaced")}</option>
          {orderPlaces(places.data ?? []).map((e) => (
            <option key={e.place.id} value={e.place.id}>
              {indented(e)}
            </option>
          ))}
        </select>
      </label>
      {badIsbn && <p role="alert">{t("scan.notIsbn")}</p>}
      {add.isError && <p role="alert">{add.error.message}</p>}
      {add.data === "already_owned" ? (
        <div role="status" className="flex flex-wrap items-center gap-2">
          <p>{t("scan.alreadyOwned", { title: title.trim() })}</p>
          <button type="button" className={secondary} onClick={() => submit(true)}>
            {t("scan.anotherCopy")}
          </button>
        </div>
      ) : (
        <button type="submit" className={primary} disabled={add.isPending}>
          {t("scan.addBook")}
        </button>
      )}
    </form>
  );
}
