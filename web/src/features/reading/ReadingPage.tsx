import { useInfiniteQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { api, type Schemas } from "../../api/client";
import { muted, primary, secondary } from "../../app/ui";
import { EmptyState } from "../../components/EmptyState";
import { ReadingIcon } from "../../components/icons";
import { Section } from "../../components/Section";
import { BookRow, type ReadBook } from "./BookRow";
import { useReadingDates } from "./dates";
import { useReadingList, useStats } from "./queries";

type Entry = Schemas["HistoryItem"];

function useHistory(status: "read" | "abandoned") {
  return useInfiniteQuery({
    queryKey: ["reading", "history", status],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const { data } = await api.GET("/v1/me/readings", {
        params: { query: { status, limit: 50, ...(pageParam ? { cursor: pageParam } : {}) } },
      });
      if (!data) throw new Error("history failed");
      return data;
    },
    getNextPageParam: (page) => page.next_cursor,
  });
}

const entriesOf = (history: ReturnType<typeof useHistory>) =>
  history.data?.pages.flatMap((p) => p.items) ?? [];

/** Finish years, the most recent first; readings without a finish date come last, under "". */
function byYear(entries: Entry[]): [string, Entry[]][] {
  const years = new Map<string, Entry[]>();
  for (const e of entries) {
    const year = e.finished_on?.slice(0, 4) ?? "";
    years.set(year, [...(years.get(year) ?? []), e]);
  }
  return [...years].sort(([a], [b]) => b.localeCompare(a));
}

function Books({ books }: { books: { key: string; book: ReadBook; note?: string }[] }) {
  return (
    <ul className="grid gap-3 sm:grid-cols-2">
      {books.map(({ key, book, note }) => (
        <li key={key} className="min-w-0">
          <BookRow book={book} {...(note ? { note } : {})} />
        </li>
      ))}
    </ul>
  );
}

function Older({ history }: { history: ReturnType<typeof useHistory> }) {
  const { t } = useTranslation();
  if (!history.hasNextPage) return null;
  return (
    <button
      type="button"
      className={`${secondary} self-center`}
      disabled={history.isFetchingNextPage}
      onClick={() => history.fetchNextPage()}
    >
      {t("history.older")}
    </button>
  );
}

export function ReadingPage() {
  const { t } = useTranslation();
  const dates = useReadingDates();
  const stats = useStats();
  const current = useReadingList("reading", 100);
  const wanted = useReadingList("to_read", 500);
  const finished = useHistory("read");
  const abandoned = useHistory("abandoned");

  const queries = [stats, current, wanted, finished, abandoned];
  const heading = <h1 className="text-3xl">{t("nav.reading")}</h1>;
  const shell = (body: React.ReactNode) => (
    <main className="flex flex-col gap-6">
      {heading}
      {body}
    </main>
  );
  if (queries.some((q) => q.isError)) return shell(<p role="alert">{t("history.failed")}</p>);
  if (queries.some((q) => q.isPending)) return shell(<p aria-busy="true">{t("common.loading")}</p>);

  const read = entriesOf(finished);
  const dropped = entriesOf(abandoned);
  const now = current.data ?? [];
  const next = wanted.data ?? [];
  if (read.length + dropped.length + now.length + next.length === 0)
    return shell(
      <EmptyState icon={<ReadingIcon />} message={t("history.empty")}>
        <Link to="/library" className={primary}>
          {t("history.browse")}
        </Link>
      </EmptyState>,
    );

  const rows = (entries: Entry[]) => entries.map((e) => ({ key: e.id, book: e, note: dates(e) }));
  return shell(
    <>
      {(stats.data?.works_read ?? 0) > 0 && (
        <p className="-mt-4 text-subtle">
          {t("history.inAll", { count: stats.data?.works_read ?? 0 })}
        </p>
      )}
      {now.length > 0 && (
        <Section title={t("history.inProgress")}>
          <Books books={now.map((b) => ({ key: b.work_id, book: b, note: dates(b) }))} />
        </Section>
      )}
      {next.length > 0 && (
        <Section title={t("history.wanted")}>
          <Books books={next.map((b) => ({ key: b.work_id, book: b }))} />
        </Section>
      )}
      {byYear(read).map(([year, entries]) => {
        const count = stats.data?.read_per_year[year];
        return (
          <Section
            key={year}
            title={year || t("history.undated")}
            aside={count ? <p className={muted}>{t("history.yearCount", { count })}</p> : null}
          >
            <Books books={rows(entries)} />
          </Section>
        );
      })}
      <Older history={finished} />
      {dropped.length > 0 && (
        <Section title={t("book.statuses.abandoned")}>
          <Books books={rows(dropped)} />
          <Older history={abandoned} />
        </Section>
      )}
    </>,
  );
}
