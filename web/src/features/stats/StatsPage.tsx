import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { api, type Schemas } from "../../api/client";
import { muted } from "../../app/ui";
import { money } from "../../lib/money";
import { formats } from "../book/CopyEditor";
import { useCurrentLibrary } from "../library/currentLibrary";

type Count = Schemas["StatCount"];

/** What a library holds, counted: what it is worth and who and what comes up most. */
export function StatsPage() {
  const { t, i18n } = useTranslation();
  const libraryId = useCurrentLibrary();
  const stats = useQuery({
    queryKey: ["stats", libraryId],
    enabled: Boolean(libraryId),
    queryFn: async () => {
      const { data } = await api.GET("/v1/libraries/{id}/stats", {
        params: { path: { id: libraryId ?? "" } },
      });
      if (!data) throw new Error("stats failed");
      return data;
    },
  });
  const s = stats.data;
  const tile = "rounded-xl border border-line bg-surface p-4";

  return (
    <main className="flex flex-col gap-6">
      <h1 className="text-3xl">{t("stats.title")}</h1>
      {!libraryId && <p>{t("shelves.noLibrary")}</p>}
      {stats.isError && <p role="alert">{t("stats.failed")}</p>}
      {s && (
        <>
          <dl className="grid gap-3 sm:grid-cols-3">
            <div className={tile}>
              <dt className={muted}>{t("stats.books")}</dt>
              <dd className="text-3xl">{s.copies}</dd>
            </div>
            {s.values.map((v) => (
              <div key={v.price.currency} className={tile}>
                <dt className={muted}>{t("stats.paid", { count: v.copies })}</dt>
                <dd className="text-3xl">{money(v.price, i18n.language)}</dd>
              </div>
            ))}
          </dl>
          {s.unpriced > 0 && <p className={muted}>{t("stats.unpriced", { count: s.unpriced })}</p>}
          <div className="grid gap-6 sm:grid-cols-2">
            <Ranking
              title={t("stats.authors")}
              counts={s.authors}
              name={(c) => (
                <Link
                  to="/library"
                  search={{ author: c.id ?? "", by: c.name }}
                  className="underline"
                >
                  {c.name}
                </Link>
              )}
            />
            <Ranking title={t("stats.series")} counts={s.series} />
            <Ranking title={t("stats.publishers")} counts={s.publishers} />
            <Ranking title={t("stats.labels")} counts={s.labels} />
            <Ranking
              title={t("stats.formats")}
              counts={s.formats}
              name={(c) => {
                const known = formats.find((f) => f === c.name);
                return known ? t(`copy.formats.${known}`) : c.name;
              }}
            />
          </div>
        </>
      )}
    </main>
  );
}

/** A list from most to fewest. The bar only repeats the number written beside it. */
function Ranking({
  title,
  counts,
  name = (c) => c.name,
}: {
  title: string;
  counts: Count[];
  name?: (c: Count) => ReactNode;
}) {
  const most = Math.max(...counts.map((c) => c.copies));
  if (counts.length === 0) return null;
  return (
    <section aria-label={title} className="flex flex-col gap-2">
      <h2 className="text-lg font-semibold">{title}</h2>
      <ol className="flex flex-col gap-2">
        {counts.map((c) => (
          <li key={c.id ?? c.name}>
            <div className="flex justify-between gap-3">
              <span className="min-w-0 truncate">{name(c)}</span>
              <span className="tabular-nums">{c.copies}</span>
            </div>
            <div
              aria-hidden="true"
              className="h-1.5 rounded-r bg-accent"
              style={{ width: `${(c.copies / most) * 100}%` }}
            />
          </li>
        ))}
      </ol>
    </section>
  );
}
