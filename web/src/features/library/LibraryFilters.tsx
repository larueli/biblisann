import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { field } from "../../app/ui";
import { maySee, useLabels } from "../labels/queries";
import { orderPlaces } from "../shelves/placeTree";
import type { InstanceFilters } from "./useLibraries";

const statuses = ["to_read", "reading", "read", "abandoned", "none"] as const;
const orders = ["title", "author", "series", "added"] as const;

export interface Choice {
  label: string;
  status: string;
  place: string;
  sort: string;
  toCheck: boolean;
}

export const everything: Choice = { label: "", status: "", place: "", sort: "", toCheck: false };

/** The query of a choice. "unplaced" stands for the books without a place. */
export function toQuery(c: Choice, q: string): InstanceFilters {
  return {
    ...(q ? { q } : {}),
    ...(c.label ? { label_id: c.label } : {}),
    ...(c.status ? { status: c.status as (typeof statuses)[number] } : {}),
    ...(c.place === "unplaced" ? { unplaced: true } : c.place ? { place_id: c.place } : {}),
    ...(c.toCheck ? { to_check: true } : {}),
    ...(c.sort ? { sort: c.sort as (typeof orders)[number] } : {}),
  };
}

const select = `${field} min-w-0`;

export function LibraryFilters({
  libraryId,
  choice,
  onChange,
}: {
  libraryId: string;
  choice: Choice;
  onChange: (c: Choice) => void;
}) {
  const { t } = useTranslation();
  const labels = useLabels().data?.filter((l) => maySee(l, libraryId)) ?? [];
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
  const set = (patch: Partial<Choice>) => onChange({ ...choice, ...patch });
  return (
    <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
      <select
        className={select}
        aria-label={t("library.byStatus")}
        value={choice.status}
        onChange={(e) => set({ status: e.target.value })}
      >
        <option value="">{t("library.anyStatus")}</option>
        {statuses.map((s) => (
          <option key={s} value={s}>
            {t(s === "none" ? "library.noStatus" : `book.statuses.${s}`)}
          </option>
        ))}
      </select>
      {places.data && places.data.length > 0 && (
        <select
          className={select}
          aria-label={t("library.byPlace")}
          value={choice.place}
          onChange={(e) => set({ place: e.target.value })}
        >
          <option value="">{t("library.anyPlace")}</option>
          <option value="unplaced">{t("shelves.unplaced")}</option>
          {orderPlaces(places.data).map(({ place, depth }) => (
            <option key={place.id} value={place.id}>
              {"\u00a0\u00a0".repeat(depth) + place.name}
            </option>
          ))}
        </select>
      )}
      {labels.length > 0 && (
        <select
          className={select}
          aria-label={t("labels.filter")}
          value={choice.label}
          onChange={(e) => set({ label: e.target.value })}
        >
          <option value="">{t("labels.all")}</option>
          {labels.map((l) => (
            <option key={l.id} value={l.id}>
              {l.name}
            </option>
          ))}
        </select>
      )}
      <select
        className={select}
        aria-label={t("library.sort")}
        value={choice.sort}
        onChange={(e) => set({ sort: e.target.value })}
      >
        <option value="">{t("library.sortDefault")}</option>
        {orders.map((o) => (
          <option key={o} value={o}>
            {t(`library.sorts.${o}`)}
          </option>
        ))}
      </select>
      <label className="col-span-full flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          checked={choice.toCheck}
          onChange={(e) => set({ toCheck: e.target.checked })}
        />
        {t("library.onlyToCheck")}
      </label>
    </div>
  );
}
