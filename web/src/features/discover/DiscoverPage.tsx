import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import type { components } from "../../api/schema";
import { muted, primary, secondary } from "../../app/ui";
import { Section } from "../../components/Section";
import { BookRow } from "../reading/BookRow";

type Proposal = components["schemas"]["ProposalBody"];

function GetBook({ book, wishlistId }: { book: Proposal; wishlistId: string | undefined }) {
  const { t } = useTranslation();
  const title = book.volume
    ? t("discover.volume", { series: book.title, volume: book.volume })
    : book.title;
  const add = useMutation({
    mutationFn: async (id: string) => {
      const { error } = await api.POST("/v1/lists/{id}/items", {
        params: { path: { id } },
        body: book.volume
          ? {
              // The same title as the series screen gives a missing volume, so it is not added twice.
              title: `${book.title}, vol. ${book.volume}`,
              authors: book.authors,
              series_name: book.title,
              series_position: book.volume,
            }
          : {
              title: book.title,
              authors: book.authors,
              ...(book.isbn13 ? { isbn13: book.isbn13 } : {}),
            },
      });
      if (error) throw new Error(problemMessage(error));
    },
  });
  return (
    <li className="flex flex-col gap-2 rounded-xl border border-line bg-surface p-3">
      <span className="font-display text-lg leading-snug">{title}</span>
      <span className={muted}>
        {[book.authors.join(", "), book.year].filter(Boolean).join(" · ")}
      </span>
      <span className={muted}>
        {t(`discover.from.${book.source}`, { name: book.why, why: book.why })}
      </span>
      <div className="mt-auto flex flex-wrap items-center gap-3">
        {add.isSuccess ? (
          <span className={muted}>{t("discover.added")}</span>
        ) : (
          wishlistId && (
            <button
              type="button"
              className={secondary}
              disabled={add.isPending}
              onClick={() => add.mutate(wishlistId)}
            >
              {t("discover.wishlist")}
            </button>
          )
        )}
        {book.shop_url && (
          <a
            href={book.shop_url}
            target="_blank"
            rel="noreferrer noopener"
            className="text-sm text-accent underline"
          >
            {t("discover.shop")}
          </a>
        )}
      </div>
      {add.error && <p role="alert">{add.error.message}</p>}
    </li>
  );
}

/** Books to read or to get, found on request. */
export function DiscoverPage() {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const found = useQuery({
    queryKey: ["discover"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/discover");
      if (!data) throw new Error("discover failed");
      return data;
    },
  });
  const lists = useQuery({
    queryKey: ["lists"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/lists");
      if (!data) throw new Error("lists failed");
      return data;
    },
  });
  const reload = () => qc.invalidateQueries({ queryKey: ["discover"] });
  const search = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST("/v1/discover");
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: reload,
  });
  const consent = useMutation({
    mutationFn: async (model: boolean) => {
      const host = found.data?.model_host ?? "";
      const { error } = await api.PUT("/v1/discover/consent", { body: { model, host } });
      if (error) throw new Error(problemMessage(error));
    },
    // Also after a refusal: the host shown may be out of date.
    onSettled: reload,
  });
  const data = found.data;
  const wishlistId = lists.data?.find((l) => l.kind === "wishlist")?.id;
  const failure = search.error ?? consent.error;
  return (
    <main className="flex flex-col gap-6">
      <h1 className="text-3xl">{t("discover.title")}</h1>
      <p className={muted}>{t("discover.intro")}</p>
      {data?.model_host && (
        <Section title={t("discover.consentTitle")}>
          <p className={muted}>
            {t(data.model_allowed ? "discover.allowed" : "discover.consent", {
              host: data.model_host,
            })}
          </p>
          <button
            type="button"
            className={`${secondary} self-start`}
            disabled={consent.isPending}
            onClick={() => consent.mutate(!data.model_allowed)}
          >
            {t(data.model_allowed ? "discover.withdraw" : "discover.allow")}
          </button>
        </Section>
      )}
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          className={primary}
          disabled={search.isPending}
          onClick={() => search.mutate()}
        >
          {t("discover.search")}
        </button>
        <span className={muted} aria-live="polite">
          {search.isPending
            ? t("discover.searching")
            : data?.updated_at
              ? t("discover.updated", {
                  date: new Date(data.updated_at).toLocaleDateString(i18n.language),
                })
              : data && t("discover.never")}
        </span>
      </div>
      {failure && <p role="alert">{failure.message}</p>}
      {data?.warnings.map((w) => (
        <p key={w} role="alert">
          {t(`discover.${w as "catalogue_failed" | "model_failed"}`)}
        </p>
      ))}
      {data?.updated_at && data.read.length + data.get.length === 0 && <p>{t("discover.empty")}</p>}
      {!!data?.read.length && (
        <Section title={t("discover.read")}>
          <ul className="grid gap-3 sm:grid-cols-2">
            {data.read.map((b) => (
              <li key={b.work_id} className="min-w-0">
                <BookRow book={b} note={b.why} />
              </li>
            ))}
          </ul>
        </Section>
      )}
      {!!data?.get.length && (
        <Section title={t("discover.get")}>
          <ul className="grid gap-3 sm:grid-cols-2">
            {data.get.map((b) => (
              <GetBook
                key={`${b.source}-${b.title}-${b.volume ?? ""}`}
                book={b}
                wishlistId={wishlistId}
              />
            ))}
          </ul>
        </Section>
      )}
    </main>
  );
}
