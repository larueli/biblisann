import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { field, primary } from "../../app/ui";
import { EmptyState } from "../../components/EmptyState";
import { LibraryIcon } from "../../components/icons";
import { BookActions } from "./BookActions";
import { chooseLibrary, useCurrentLibrary } from "./currentLibrary";
import { canRefresh, RefreshLibraryButton } from "./RefreshButtons";
import { useCreateLibrary, useInstances, useLibraries } from "./useLibraries";

function Shelf({ libraryId }: { libraryId: string }) {
  const { t } = useTranslation();
  const role = useLibraries().data?.find((l) => l.id === libraryId)?.role;
  const [q, setQ] = useState("");
  const instances = useInstances(libraryId, q);
  return (
    <section className="flex flex-col gap-3">
      <input
        type="search"
        className={field}
        placeholder={t("library.search")}
        aria-label={t("library.search")}
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
      {canRefresh(role) && <RefreshLibraryButton libraryId={libraryId} />}
      {instances.isPending && <p>{t("common.loading")}</p>}
      {instances.data?.length === 0 && (
        <EmptyState icon={<LibraryIcon />} message={t(q ? "library.noResults" : "library.empty")}>
          {!q && (
            <Link to="/scan/$libraryId" params={{ libraryId }} className={primary}>
              {t("library.addFirst")}
            </Link>
          )}
        </EmptyState>
      )}
      <ul className="flex flex-col divide-y divide-line rounded-xl border border-line bg-surface px-3 empty:hidden">
        {instances.data?.map((i) => (
          <li key={i.id} className="flex gap-3 py-2">
            {i.cover_id ? (
              <img
                src={`/v1/covers/${i.cover_id}?thumb=1`}
                alt=""
                loading="lazy"
                className="h-16 w-11 rounded object-cover"
              />
            ) : (
              <div
                className="h-16 w-11 rounded bg-slate-300 dark:bg-slate-700"
                aria-hidden="true"
              />
            )}
            <div>
              <p className="font-medium">{i.title}</p>
              <p className="text-sm text-slate-600 dark:text-slate-300">{i.authors.join(", ")}</p>
              {i.isbn13 && <p className="text-xs text-slate-500">{i.isbn13}</p>}
              <BookActions item={i} />
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function LibraryPage() {
  const { t } = useTranslation();
  const libraries = useLibraries();
  const create = useCreateLibrary();
  const [newName, setNewName] = useState("");
  const current = useCurrentLibrary();

  return (
    <main className="flex flex-col gap-4">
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

      {libraries.data?.length === 0 && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate(newName);
          }}
        >
          <p>{t("library.firstRun")}</p>
          <input
            className={field}
            required
            placeholder={t("library.namePlaceholder")}
            aria-label={t("library.name")}
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
          />
          <button type="submit" className={primary}>
            {t("library.create")}
          </button>
          {create.isError && <p role="alert">{create.error.message}</p>}
        </form>
      )}

      {current && <Shelf key={current} libraryId={current} />}
    </main>
  );
}
