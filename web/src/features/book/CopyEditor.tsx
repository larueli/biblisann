import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage, type Schemas } from "../../api/client";
import { field, primary, secondary } from "../../app/ui";
import { indented, orderPlaces } from "../shelves/placeTree";

type Copy = Schemas["InstanceBody"];

export const conditions = ["ok", "worn", "damaged"] as const;

/** My copy of a book: where it is, what shape it is in, when it came, and taking it away. */
export function CopyEditor({ copy, onRemoved }: { copy: Copy; onRemoved: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [notes, setNotes] = useState(copy.notes);
  const [condition, setCondition] = useState(copy.condition);
  const [kind, setKind] = useState(copy.kind);
  const [got, setGot] = useState(copy.acquired_on ?? "");
  const [place, setPlace] = useState(copy.place_id ?? "");
  const [confirming, setConfirming] = useState(false);
  const places = useQuery({
    queryKey: ["places", copy.library_id],
    queryFn: async () => {
      const { data } = await api.GET("/v1/libraries/{id}/places", {
        params: { path: { id: copy.library_id } },
      });
      if (!data) throw new Error("places failed");
      return data;
    },
  });
  const lists = () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: ["instances"] }),
      qc.invalidateQueries({ queryKey: ["shelf", copy.library_id] }),
    ]);

  const save = useMutation({
    mutationFn: async () => {
      // The update replaces the copy: what is left out is cleared.
      const { data, error } = await api.PUT("/v1/instances/{id}", {
        params: { path: { id: copy.id } },
        body: {
          edition_id: copy.edition_id,
          ...(place ? { place_id: place } : {}),
          kind,
          condition,
          notes,
          ...(got ? { acquired_on: got } : {}),
        },
      });
      if (!data) throw new Error(problemMessage(error));
    },
    onSuccess: () =>
      Promise.all([qc.invalidateQueries({ queryKey: ["instance", copy.id] }), lists()]),
  });
  const remove = useMutation({
    mutationFn: async () => {
      const { response, error } = await api.DELETE("/v1/instances/{id}", {
        params: { path: { id: copy.id } },
      });
      if (!response.ok) throw new Error(problemMessage(error));
    },
    // The page of the copy stays as it is, to offer to undo.
    onSuccess: async () => {
      onRemoved();
      await lists();
    },
  });
  const label = "flex flex-col gap-1 text-sm";

  return (
    <section
      aria-label={t("copy.title")}
      className="flex flex-col gap-4 rounded-xl border border-line bg-surface p-4"
    >
      <h2 className="text-lg font-semibold">{t("copy.title")}</h2>
      <form
        className="grid gap-3 sm:grid-cols-2"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          save.mutate();
        }}
        onChange={() => save.reset()}
      >
        <label className={label}>
          {t("book.place")}
          <select className={field} value={place} onChange={(e) => setPlace(e.target.value)}>
            <option value="">{t("shelves.unplaced")}</option>
            {orderPlaces(places.data ?? []).map((e) => (
              <option key={e.place.id} value={e.place.id}>
                {indented(e)}
              </option>
            ))}
          </select>
        </label>
        <label className={label}>
          {t("copy.got")}
          <input
            type="date"
            className={field}
            value={got}
            onChange={(e) => setGot(e.target.value)}
          />
        </label>
        <label className={label}>
          {t("copy.condition")}
          <select
            className={field}
            value={condition}
            onChange={(e) => setCondition(e.target.value)}
          >
            {/* A value written by another client is kept and shown as it is. */}
            {[...new Set([...conditions, copy.condition])].map((c) => (
              <option key={c} value={c}>
                {t(`copy.conditions.${c}`, { defaultValue: c })}
              </option>
            ))}
          </select>
        </label>
        <label className={label}>
          {t("copy.kind")}
          <select
            className={field}
            value={kind}
            onChange={(e) => setKind(e.target.value as Copy["kind"])}
          >
            <option value="print">{t("copy.kinds.print")}</option>
            <option value="ebook">{t("copy.kinds.ebook")}</option>
          </select>
        </label>
        <label className={`${label} sm:col-span-2`}>
          {t("book.notes")}
          <textarea
            className={field}
            rows={3}
            maxLength={10000}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
          />
        </label>
        <div className="flex items-center gap-3 sm:col-span-2">
          <button type="submit" className={primary} disabled={save.isPending}>
            {t("book.save")}
          </button>
          {save.isSuccess && <p role="status">{t("book.saved")}</p>}
          {save.isError && <p role="alert">{save.error.message}</p>}
        </div>
      </form>
      <div className="flex flex-wrap items-center gap-2 border-t border-line pt-3">
        {confirming ? (
          <>
            <p className="w-full text-sm">{t("copy.removeWarning")}</p>
            <button type="button" className={primary} onClick={() => remove.mutate()}>
              {t("copy.confirmRemove")}
            </button>
            <button type="button" className={secondary} onClick={() => setConfirming(false)}>
              {t("places.keep")}
            </button>
          </>
        ) : (
          <button type="button" className={secondary} onClick={() => setConfirming(true)}>
            {t("copy.remove")}
          </button>
        )}
        {remove.isError && <p role="alert">{remove.error.message}</p>}
      </div>
    </section>
  );
}
