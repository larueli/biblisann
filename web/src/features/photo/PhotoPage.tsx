import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import { field, muted, primary } from "../../app/ui";
import { orderPlaces } from "../shelves/placeTree";
import { shrink } from "./shrink";

interface Row {
  /** Also the idempotency key: trying again never adds the book twice. */
  key: string;
  title: string;
  authors: string;
  keep: boolean;
  result?: "added" | "already_owned" | "failed";
}

const names = (authors: string) =>
  authors
    .split(",")
    .map((a) => a.trim())
    .filter(Boolean);

const addable = (r: Row) =>
  r.keep &&
  r.title.trim() !== "" &&
  names(r.authors).length > 0 &&
  (!r.result || r.result === "failed");

/** Read a shelf from a photo, correct the list, then add it. Nothing is added without that. */
export function PhotoPage() {
  const { t } = useTranslation();
  const { libraryId } = useParams({ strict: false }) as { libraryId: string };
  const queries = useQueryClient();
  const [rows, setRows] = useState<Row[]>();
  const [place, setPlace] = useState("");
  const model = useQuery({
    queryKey: ["shelf-photo"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/shelf-photo");
      if (!data) throw new Error("shelf photo failed");
      return data;
    },
  });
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
  const host = model.data?.model_host;

  const read = useMutation({
    mutationFn: async (file: File) => {
      const picture = await shrink(file);
      const { data, error } = await api.POST("/v1/libraries/{id}/shelf-photo", {
        params: { path: { id: libraryId }, query: { host: host ?? "" } },
        // The body is the picture itself, not JSON.
        body: picture as unknown as string,
        bodySerializer: (body) => body,
        headers: { "Content-Type": "image/jpeg" },
      });
      if (!data) throw new Error(problemMessage(error));
      return data.books;
    },
    onSuccess: (books) =>
      setRows(
        books.map((b) => ({
          key: crypto.randomUUID(),
          title: b.title,
          authors: b.authors.join(", "),
          keep: true,
        })),
      ),
  });

  const change = (key: string, patch: Partial<Row>) =>
    setRows((all) => all?.map((r) => (r.key === key ? { ...r, ...patch } : r)));

  const add = useMutation({
    // One after the other: the server charges each, and a failure leaves the rest to try again.
    mutationFn: async (chosen: Row[]) => {
      for (const row of chosen) {
        const { data } = await api.POST("/v1/libraries/{id}/books", {
          params: { path: { id: libraryId }, header: { "Idempotency-Key": row.key } },
          body: {
            title: row.title.trim(),
            authors: names(row.authors),
            ...(place ? { place_id: place } : {}),
          },
        });
        change(row.key, { result: (data?.status as Row["result"]) ?? "failed" });
      }
    },
    onSettled: () => queries.invalidateQueries({ queryKey: ["instances", libraryId] }),
  });

  const chosen = rows?.filter(addable) ?? [];
  return (
    <main className="flex flex-col gap-4">
      <h1 className="text-3xl">{t("photo.title")}</h1>
      <Link to="/library" className="self-start underline">
        {t("book.back")}
      </Link>
      {model.data && !host && <p>{t("photo.off")}</p>}
      {host && (
        <>
          <p className="max-w-prose">{t("photo.sent", { host })}</p>
          {places.data && places.data.length > 0 && (
            <label className="flex flex-col gap-1">
              {t("photo.place")}
              <select className={field} value={place} onChange={(e) => setPlace(e.target.value)}>
                <option value="">{t("shelves.unplaced")}</option>
                {orderPlaces(places.data).map(({ place: p, depth }) => (
                  <option key={p.id} value={p.id}>
                    {"\u00a0\u00a0".repeat(depth) + p.name}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label className="flex flex-col gap-1">
            {t("photo.pick")}
            <input
              type="file"
              accept="image/*"
              className={field}
              disabled={read.isPending || add.isPending}
              onChange={(e) => {
                const file = e.target.files?.[0];
                // The same photo can be picked again after a failure.
                e.target.value = "";
                if (file) {
                  setRows(undefined);
                  read.mutate(file);
                }
              }}
            />
          </label>
        </>
      )}
      {read.isPending && <p aria-busy="true">{t("photo.reading")}</p>}
      {read.isError && <p role="alert">{read.error.message || t("photo.failed")}</p>}
      {rows?.length === 0 && <p>{t("photo.nothing")}</p>}
      {rows && rows.length > 0 && (
        <>
          <p className={muted}>{t("photo.review")}</p>
          <ul className="flex flex-col divide-y divide-line rounded-xl border border-line bg-surface px-3">
            {rows.map((r) => (
              <li key={r.key} className="flex items-start gap-3 py-3">
                <input
                  type="checkbox"
                  className="mt-3"
                  aria-label={t("photo.keep", { title: r.title })}
                  checked={r.keep}
                  onChange={(e) => change(r.key, { keep: e.target.checked })}
                />
                <div className="flex min-w-0 flex-1 flex-col gap-2">
                  <input
                    className={field}
                    aria-label={t("photo.bookTitle")}
                    value={r.title}
                    onChange={(e) => change(r.key, { title: e.target.value })}
                  />
                  <input
                    className={field}
                    aria-label={t("photo.authors")}
                    placeholder={t("photo.authorNeeded")}
                    value={r.authors}
                    onChange={(e) => change(r.key, { authors: e.target.value })}
                  />
                  {r.result && <p className="text-sm">{t(`photo.results.${r.result}`)}</p>}
                </div>
              </li>
            ))}
          </ul>
          <button
            type="button"
            className={`${primary} self-start`}
            disabled={chosen.length === 0 || add.isPending}
            onClick={() => add.mutate(chosen)}
          >
            {t("photo.add", { count: chosen.length })}
          </button>
        </>
      )}
    </main>
  );
}
