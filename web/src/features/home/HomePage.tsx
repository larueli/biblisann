import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import { api, type Schemas } from "../../api/client";
import { muted, primary } from "../../app/ui";
import { EmptyState } from "../../components/EmptyState";
import { LibraryIcon } from "../../components/icons";
import { Cover } from "../library/Cover";
import { CreateLibrary } from "../library/CreateLibrary";
import { useCurrentLibrary } from "../library/currentLibrary";
import { useLibraries } from "../library/useLibraries";

type Item = Schemas["InstanceListItem"];

async function listCopies(libraryId: string, query: { q?: string; limit: number }) {
  const { data } = await api.GET("/v1/libraries/{id}/instances", {
    params: { path: { id: libraryId }, query },
  });
  if (!data) throw new Error("instances failed");
  return data.items ?? [];
}

const coverOf = (copy: Item | undefined) =>
  copy?.cover_id ? `/v1/covers/${copy.cover_id}?thumb=1` : undefined;

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  const id = useId();
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <h2 id={id} className="text-xl font-semibold">
        {title}
      </h2>
      {children}
    </section>
  );
}

function OverdueLoans() {
  const { t } = useTranslation();
  const loans = useQuery({
    queryKey: ["loans"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/loans", { params: { query: {} } });
      if (!data) throw new Error("loans failed");
      return data;
    },
  });
  // The calendar day where the reader is, written like the API's dates.
  const today = new Date().toLocaleDateString("en-CA");
  const late = loans.data?.filter((l) => !l.returned_on && l.due_on && l.due_on < today) ?? [];
  if (late.length === 0) return null;
  return (
    <Section title={t("home.overdue")}>
      <ul className="flex flex-col divide-y divide-line rounded-xl border border-red-400 bg-surface px-3">
        {late.map((l) => (
          <li key={l.id}>
            <Link to="/loans" className="flex flex-col py-2">
              <span className="font-medium">{l.title}</span>
              <span className={muted}>
                {t(l.direction === "lent" ? "loans.lentTo" : "loans.borrowedFrom", {
                  name: l.counterparty,
                })}
                <span className="ml-2">{t("loans.due", { date: l.due_on })}</span>
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </Section>
  );
}

/**
 * The reading list knows works, not copies: find the copy in the current library to show its cover
 * and open its page.
 */
function ReadingBook({
  libraryId,
  work,
}: {
  libraryId: string;
  work: { work_id: string; title: string; authors: string[] };
}) {
  const copy = useQuery({
    queryKey: ["instances", libraryId, "work", work.work_id],
    queryFn: async () =>
      (await listCopies(libraryId, { q: work.title.slice(0, 200), limit: 20 })).find(
        (i) => i.work_id === work.work_id,
      ) ?? null,
  });
  const content = (
    <>
      <Cover
        book={{
          id: copy.data?.id ?? work.work_id,
          title: work.title,
          src: coverOf(copy.data ?? undefined),
        }}
        className="h-24 w-16 shrink-0"
      />
      <span className="flex min-w-0 flex-col">
        <span className="line-clamp-2 font-display text-lg leading-snug">{work.title}</span>
        <span className={`${muted} truncate`}>{work.authors.join(", ")}</span>
      </span>
    </>
  );
  const shape = "flex items-center gap-3 rounded-xl border border-line bg-surface p-3";
  return copy.data ? (
    <Link to="/book/$instanceId" params={{ instanceId: copy.data.id }} className={shape}>
      {content}
    </Link>
  ) : (
    <div className={shape}>{content}</div>
  );
}

function ReadingNow({ libraryId }: { libraryId: string }) {
  const { t } = useTranslation();
  const reading = useQuery({
    queryKey: ["reading", "reading"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/me/reading", {
        params: { query: { status: "reading", limit: 6 } },
      });
      if (!data) throw new Error("reading failed");
      return data;
    },
  });
  if (!reading.data?.length) return null;
  return (
    <Section title={t("home.readingNow")}>
      <ul className="grid gap-3 sm:grid-cols-2">
        {reading.data.map((w) => (
          <li key={w.work_id} className="min-w-0">
            <ReadingBook libraryId={libraryId} work={w} />
          </li>
        ))}
      </ul>
    </Section>
  );
}

function RecentlyAdded({ libraryId }: { libraryId: string }) {
  const { t } = useTranslation();
  const recent = useQuery({
    queryKey: ["instances", libraryId, "recent"],
    queryFn: () => listCopies(libraryId, { limit: 12 }),
  });
  if (recent.isError) return <p role="alert">{t("home.failed")}</p>;
  if (!recent.data) return <p>{t("common.loading")}</p>;
  if (recent.data.length === 0)
    return (
      <EmptyState icon={<LibraryIcon />} message={t("library.empty")}>
        <Link to="/scan/$libraryId" params={{ libraryId }} className={primary}>
          {t("library.addFirst")}
        </Link>
      </EmptyState>
    );
  return (
    <Section title={t("home.recent")}>
      <ul className="flex snap-x gap-3 overflow-x-auto pb-2">
        {recent.data.map((i) => (
          <li key={i.id} className="w-28 shrink-0 snap-start">
            <Link
              to="/book/$instanceId"
              params={{ instanceId: i.id }}
              className="flex flex-col gap-1.5"
            >
              <Cover
                book={{ id: i.id, title: i.title, src: coverOf(i) }}
                className="aspect-2/3 w-full"
              />
              <span className="line-clamp-2 font-display text-sm leading-snug">{i.title}</span>
            </Link>
          </li>
        ))}
      </ul>
    </Section>
  );
}

function Figures() {
  const { t, i18n } = useTranslation();
  const stats = useQuery({
    queryKey: ["reading", "stats"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/me/stats");
      if (!data) throw new Error("stats failed");
      return data;
    },
  });
  const s = stats.data;
  const total = Object.values(s?.by_status ?? {}).reduce((a, b) => a + b, 0);
  if (!s || (total === 0 && s.graded === 0)) return null;
  const figures: [string, string][] = [
    [t("home.readThisYear"), String(s.read_per_year[String(new Date().getFullYear())] ?? 0)],
    [t("home.readEver"), String(s.by_status.read ?? 0)],
    [t("home.toRead"), String(s.by_status.to_read ?? 0)],
  ];
  if (s.graded > 0)
    figures.push([
      t("home.averageGrade"),
      s.average_grade.toLocaleString(i18n.language, { maximumFractionDigits: 1 }),
    ]);
  return (
    <Section title={t("home.figures")}>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {figures.map(([label, value]) => (
          <div key={label} className="rounded-xl border border-line bg-surface p-3">
            <dt className={muted}>{label}</dt>
            <dd className="text-3xl font-semibold">{value}</dd>
          </div>
        ))}
      </dl>
    </Section>
  );
}

export function HomePage() {
  const { t } = useTranslation();
  const libraries = useLibraries();
  const libraryId = useCurrentLibrary();
  return (
    <main className="flex flex-col gap-6">
      <h1 className="text-3xl">{t("nav.home")}</h1>
      {libraries.isError && <p role="alert">{t("home.failed")}</p>}
      {libraries.data?.length === 0 && <CreateLibrary />}
      {libraryId && (
        <>
          <OverdueLoans />
          <ReadingNow libraryId={libraryId} />
          <RecentlyAdded libraryId={libraryId} />
          <Figures />
        </>
      )}
    </main>
  );
}
