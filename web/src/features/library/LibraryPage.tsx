import { Link, useSearch } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { field, muted, primary, secondary } from "../../app/ui";
import { EmptyState } from "../../components/EmptyState";
import { LibraryIcon } from "../../components/icons";
import { useLabels } from "../labels/queries";
import { Cover } from "./Cover";
import { CreateLibrary } from "./CreateLibrary";
import { chooseLibrary, useCurrentLibrary } from "./currentLibrary";
import { everything, LibraryFilters, toQuery } from "./LibraryFilters";
import { canRefresh, RefreshLibraryButton } from "./RefreshButtons";
import { useInstances, useLibraries } from "./useLibraries";

type Layout = "grid" | "list";
const layoutKey = "biblisann.layout";

function Shelf({ libraryId }: { libraryId: string }) {
  const { t } = useTranslation();
  const role = useLibraries().data?.find((l) => l.id === libraryId)?.role;
  const [q, setQ] = useState("");
  const [layout, setLayout] = useState<Layout>(() =>
    localStorage.getItem(layoutKey) === "list" ? "list" : "grid",
  );
  const [chosen, setChosen] = useState(everything);
  const { author, by } = useSearch({ strict: false }) as { author?: string; by?: string };
  // A label deleted meanwhile no longer filters.
  const labels = useLabels().data;
  const choice = {
    ...chosen,
    label: labels?.some((l) => l.id === chosen.label) ? chosen.label : "",
  };
  const narrowed = Boolean(q || choice.status || choice.place || choice.toCheck || author);
  const instances = useInstances(libraryId, {
    ...toQuery(choice, q),
    ...(author ? { author_id: author } : {}),
  });
  const books = instances.data?.pages.flatMap((page) => page.items ?? []);
  const grid = layout === "grid";
  return (
    <section className="flex flex-col gap-3">
      <div className="flex gap-2">
        <input
          type="search"
          className={field}
          placeholder={t("library.search")}
          aria-label={t("library.search")}
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
        <button
          type="button"
          className={`${secondary} shrink-0`}
          onClick={() => {
            const next = grid ? "list" : "grid";
            localStorage.setItem(layoutKey, next);
            setLayout(next);
          }}
        >
          {t(grid ? "library.showList" : "library.showCovers")}
        </button>
      </div>
      <LibraryFilters libraryId={libraryId} choice={choice} onChange={setChosen} />
      <div className="flex flex-wrap items-center gap-3 text-sm">
        {author && (
          <span className="flex items-center gap-2">
            {t("library.byAuthor", { name: by ?? "" })}
            <Link to="/library" search={{}} className="text-accent underline">
              {t("library.allBooks")}
            </Link>
          </span>
        )}
        <Link to="/labels" className="text-accent underline">
          {t("labels.manage")}
        </Link>
      </div>
      {instances.isPending && <p>{t("common.loading")}</p>}
      {books?.length === 0 && (
        <EmptyState
          icon={<LibraryIcon />}
          message={t(
            narrowed
              ? "library.noResults"
              : choice.label
                ? "library.noneLabelled"
                : "library.empty",
          )}
        >
          {!narrowed && !choice.label && (
            <Link to="/scan/$libraryId" params={{ libraryId }} className={primary}>
              {t("library.addFirst")}
            </Link>
          )}
        </EmptyState>
      )}
      <ul
        className={
          grid
            ? "grid grid-cols-3 gap-x-3 gap-y-5 sm:grid-cols-4 lg:grid-cols-6"
            : "flex flex-col divide-y divide-line rounded-xl border border-line bg-surface px-3 empty:hidden"
        }
      >
        {books?.map((i) => (
          <li key={i.id} className="min-w-0">
            <Link
              to="/book/$instanceId"
              params={{ instanceId: i.id }}
              className={grid ? "flex flex-col gap-1.5" : "flex gap-4 py-3"}
            >
              <Cover
                book={{
                  id: i.id,
                  title: i.title,
                  src: i.cover_id ? `/v1/covers/${i.cover_id}?thumb=1` : undefined,
                }}
                className={grid ? "aspect-2/3 w-full" : "h-24 w-16 shrink-0"}
              />
              <span className="flex min-w-0 flex-col">
                <span
                  className={`font-display leading-snug ${grid ? "line-clamp-2 text-sm" : "text-lg"}`}
                >
                  {i.title}
                </span>
                <span className={`${muted} ${grid ? "truncate text-xs" : ""}`}>
                  {i.authors.join(", ")}
                </span>
                {i.to_check && <span className="text-xs text-accent">{t("library.toCheck")}</span>}
                {!grid && i.isbn13 && <span className="text-xs text-subtle">{i.isbn13}</span>}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {instances.hasNextPage && (
        <button
          type="button"
          className={`${secondary} self-center`}
          disabled={instances.isFetchingNextPage}
          onClick={() => instances.fetchNextPage()}
        >
          {t("library.more")}
        </button>
      )}
      {canRefresh(role) && <RefreshLibraryButton libraryId={libraryId} />}
    </section>
  );
}

export function LibraryPage() {
  const { t } = useTranslation();
  const libraries = useLibraries();
  const current = useCurrentLibrary();

  return (
    <main className="flex flex-col gap-4">
      <h1 className="text-3xl">{t("nav.library")}</h1>
      {libraries.data && libraries.data.length > 0 && (
        <select
          aria-label={t("library.choose")}
          className={field}
          value={current ?? ""}
          onChange={(e) => chooseLibrary(e.target.value)}
        >
          {libraries.data.map((l) => (
            <option key={l.id} value={l.id}>
              {l.name}
            </option>
          ))}
        </select>
      )}

      {libraries.data?.length === 0 && <CreateLibrary />}

      {current && <Shelf key={current} libraryId={current} />}
    </main>
  );
}
