import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ComponentProps, type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage, type Schemas } from "../../api/client";
import { field, muted, secondary } from "../../app/ui";
import { NameInput } from "../names/NameInput";
import { type Contributor, ContributorFields } from "./ContributorFields";

// Offered as suggestions: any language code can be typed.
const languages = ["ar", "de", "en", "es", "fr", "it", "ja", "la", "nl", "pl", "pt", "ru", "zh"];
const texts = ["subtitle", "publisher", "language"] as const;
const numbers = ["published_year", "published_month", "published_day", "pages"] as const;
type Field = (typeof texts)[number] | (typeof numbers)[number] | "description" | "position";

/**
 * Correct the details of a book by hand or ask the providers again. They are shared by every
 * library that holds it; only an administrator can shield it from providers.
 */
export function EditionEditor({ editionId, isAdmin }: { editionId: string; isAdmin: boolean }) {
  const { t, i18n } = useTranslation();
  const languageName = new Intl.DisplayNames([i18n.language], { type: "language" });
  const qc = useQueryClient();
  const edition = useQuery({
    queryKey: ["edition", editionId],
    queryFn: async () => {
      const { data } = await api.GET("/v1/editions/{id}", { params: { path: { id: editionId } } });
      if (!data) throw new Error("edition failed");
      return data;
    },
  });
  // Missing or null: not edited, the stored value is shown and nothing is sent.
  const [title, setTitle] = useState<string | null>(null);
  const [changes, setChanges] = useState<Partial<Record<Field, string>>>({});
  const [authors, setAuthors] = useState<string[] | null>(null);
  const [series, setSeries] = useState<string | null>(null);
  const [contributors, setContributors] = useState<Contributor[] | null>(null);
  const [price, setPrice] = useState<{ amount?: string; currency?: string }>({});
  const shownAuthors = authors ?? (edition.data?.authors.length ? edition.data.authors : [""]);
  const shownSeries = series ?? edition.data?.series_name ?? "";
  const stored = (name: Field) =>
    String((name === "position" ? edition.data?.series_position : edition.data?.[name]) ?? "");
  const shown = (name: Field) => changes[name] ?? stored(name);
  const change = (name: Field, value: string) => setChanges((c) => ({ ...c, [name]: value }));
  const shownCurrency = price.currency ?? edition.data?.list_price?.currency ?? "EUR";
  const refresh = async () => {
    await qc.invalidateQueries({ queryKey: ["edition", editionId] });
    await qc.invalidateQueries({ queryKey: ["instances"] });
  };
  const params = { params: { path: { id: editionId } } };
  const save = useMutation({
    mutationFn: async () => {
      const body: Schemas["Update-editionRequest"] = {};
      if (title !== null) body.title = title.trim();
      if (authors) body.authors = authors.map((a) => a.trim()).filter(Boolean);
      if (price.amount !== undefined || price.currency !== undefined) {
        const amount = (price.amount ?? edition.data?.list_price?.amount ?? "").replace(",", ".");
        body.list_price = amount ? { amount, currency: shownCurrency } : { amount: "" };
      }
      if (contributors)
        body.contributors = contributors
          .filter((c) => c.name.trim())
          .map((c) => ({
            name: c.name.trim(),
            role: c.role,
            ...(c.role === "other" ? { label: c.label?.trim() ?? "" } : {}),
          }));
      for (const name of texts) {
        const value = changes[name];
        if (value !== undefined) body[name] = value.trim();
      }
      // An empty number clears the stored one.
      for (const name of numbers) {
        const value = changes[name];
        if (value !== undefined) body[name] = Number(value);
      }
      if (changes.description !== undefined) body.description = changes.description;
      // The series and its position go together: sending one alone would erase the other.
      if (series !== null || changes.position !== undefined) {
        body.series_name = shownSeries.trim();
        if (shown("position") !== "") body.series_position = Number(shown("position"));
      }
      const { error } = await api.PATCH("/v1/editions/{id}", { ...params, body });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: async () => {
      setTitle(null);
      setChanges({});
      setAuthors(null);
      setSeries(null);
      setContributors(null);
      setPrice({});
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

  const input = (name: Exclude<Field, "description">, props: ComponentProps<"input">) => (
    <label className="flex flex-col gap-1">
      {t(`catalogAdmin.fields.${name}`)}
      <input
        {...props}
        className={field}
        value={shown(name)}
        onChange={(e) => change(name, e.target.value)}
      />
    </label>
  );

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
        <p className={muted}>{t("catalogAdmin.shared")}</p>
        <label className="flex flex-col gap-1">
          {t("catalogAdmin.editTitle")}
          <input
            className={field}
            required
            value={title ?? edition.data?.title ?? ""}
            onChange={(e) => setTitle(e.target.value)}
          />
        </label>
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
        <ContributorFields
          value={contributors ?? edition.data?.contributors ?? []}
          onChange={setContributors}
        />
        <NameInput
          kind="series"
          label={t("catalogAdmin.series")}
          value={shownSeries}
          onChange={setSeries}
        />
        {input("position", { type: "number", step: "any", min: 0 })}
        {input("subtitle", {})}
        {input("publisher", {})}
        {input("published_year", { type: "number", min: 0, max: 9999 })}
        {input("published_month", { type: "number", min: 0, max: 12 })}
        {input("published_day", { type: "number", min: 0, max: 31 })}
        {input("language", { list: "languages", maxLength: 35 })}
        <datalist id="languages">
          {languages.map((code) => (
            <option key={code} value={code}>
              {languageName.of(code)}
            </option>
          ))}
        </datalist>
        {input("pages", { type: "number", min: 0, max: 100000 })}
        <div className="grid grid-cols-[1fr_auto] gap-2">
          <label className="flex flex-col gap-1">
            {t("catalogAdmin.fields.list_price")}
            <input
              className={field}
              inputMode="decimal"
              pattern="[0-9]{1,9}([.,][0-9]{1,2})?"
              value={price.amount ?? edition.data?.list_price?.amount ?? ""}
              onChange={(e) => setPrice((p) => ({ ...p, amount: e.target.value }))}
            />
          </label>
          <label className="flex flex-col gap-1">
            {t("copy.currency")}
            <input
              className={`${field} w-20`}
              pattern="[A-Z]{3}"
              maxLength={3}
              value={shownCurrency}
              onChange={(e) => setPrice((p) => ({ ...p, currency: e.target.value.toUpperCase() }))}
            />
          </label>
        </div>
        <label className="flex flex-col gap-1">
          {t("catalogAdmin.fields.description")}
          <textarea
            className={field}
            rows={4}
            value={shown("description")}
            onChange={(e) => change("description", e.target.value)}
          />
        </label>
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
        {isAdmin && (
          <label className="flex items-center gap-1">
            <input
              type="checkbox"
              checked={edition.data?.sync_excluded === true}
              onChange={(e) => exclude.mutate(e.target.checked)}
            />
            {t("catalogAdmin.exclude")}
          </label>
        )}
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
