import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import { field, muted, secondary } from "../../app/ui";
import { NameInput } from "../names/NameInput";

/** Administrators fix the shared catalog by hand, refresh it, or shield it from providers. */
export function CatalogAdmin({ editionId }: { editionId: string }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const edition = useQuery({
    queryKey: ["edition", editionId],
    queryFn: async () => {
      const { data } = await api.GET("/v1/editions/{id}", { params: { path: { id: editionId } } });
      if (!data) throw new Error("edition failed");
      return data;
    },
  });
  const [title, setTitle] = useState("");
  // null: not edited, the stored value is shown and nothing is sent.
  const [authors, setAuthors] = useState<string[] | null>(null);
  const [series, setSeries] = useState<string | null>(null);
  const shownAuthors = authors ?? (edition.data?.authors.length ? edition.data.authors : [""]);
  const shownSeries = series ?? edition.data?.series_name ?? "";
  const refresh = async () => {
    await qc.invalidateQueries({ queryKey: ["edition", editionId] });
    await qc.invalidateQueries({ queryKey: ["instances"] });
  };
  const params = { params: { path: { id: editionId } } };
  const save = useMutation({
    mutationFn: async () => {
      const { error } = await api.PATCH("/v1/editions/{id}", {
        ...params,
        body: {
          ...(title ? { title } : {}),
          ...(authors ? { authors: authors.map((a) => a.trim()).filter(Boolean) } : {}),
          ...(series !== null
            ? {
                series_name: series.trim(),
                // Sending a series without its position would erase the position.
                ...(edition.data?.series_position !== undefined
                  ? { series_position: edition.data.series_position }
                  : {}),
              }
            : {}),
        },
      });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: async () => {
      setTitle("");
      setAuthors(null);
      setSeries(null);
      await refresh();
    },
  });
  const providers = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST("/v1/editions/{id}/refresh", params);
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: refresh,
  });
  const exclude = useMutation({
    mutationFn: async (excluded: boolean) => {
      const { error } = await api.PUT("/v1/editions/{id}/sync-excluded", {
        ...params,
        body: { excluded },
      });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: refresh,
  });
  const err = save.error ?? providers.error ?? exclude.error;

  return (
    <fieldset className="flex flex-col gap-2 rounded-lg border border-line p-2">
      <legend className={muted}>{t("catalogAdmin.title")}</legend>
      <form
        className="flex flex-col gap-2"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <input
          className={field}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder={edition.data?.title ?? t("catalogAdmin.editTitle")}
          aria-label={t("catalogAdmin.editTitle")}
        />
        {shownAuthors.map((author, i) => (
          <NameInput
            // biome-ignore lint/suspicious/noArrayIndexKey: the position is the identity of a field
            key={i}
            kind="authors"
            label={t("catalogAdmin.author", { n: i + 1 })}
            value={author}
            onChange={(value) => setAuthors(shownAuthors.map((a, j) => (j === i ? value : a)))}
          />
        ))}
        <button
          type="button"
          className={`${secondary} self-start`}
          onClick={() => setAuthors([...shownAuthors, ""])}
        >
          {t("catalogAdmin.addAuthor")}
        </button>
        <NameInput
          kind="series"
          label={t("catalogAdmin.series")}
          value={shownSeries}
          onChange={setSeries}
        />
        <button type="submit" className={`${secondary} self-start`}>
          {t("catalogAdmin.save")}
        </button>
      </form>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className={secondary}
          disabled={edition.data?.sync_excluded === true}
          onClick={() => providers.mutate()}
        >
          {t("catalogAdmin.refresh")}
        </button>
        <label className="flex items-center gap-1">
          <input
            type="checkbox"
            checked={edition.data?.sync_excluded === true}
            onChange={(e) => exclude.mutate(e.target.checked)}
          />
          {t("catalogAdmin.exclude")}
        </label>
      </div>
      {edition.data?.sync_status && (
        <p role="status" className={muted}>
          {t(`catalogAdmin.status.${edition.data.sync_status}`)}
        </p>
      )}
      {err && <p role="alert">{err.message}</p>}
    </fieldset>
  );
}
