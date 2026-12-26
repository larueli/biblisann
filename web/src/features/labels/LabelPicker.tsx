import { useMutation } from "@tanstack/react-query";
import { type FormEvent, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import { secondary } from "../../app/ui";
import { useLibraries } from "../library/useLibraries";
import { LabelChip, LabelDot } from "./LabelChip";
import { LabelFields } from "./LabelFields";
import {
  type Label,
  type LabelColor,
  type LabelKind,
  maySee,
  useLabels,
  useLabelsChanged,
  useLabelsOn,
} from "./queries";

const path = "/v1/labels/{id}/targets/{kind}/{target_id}";

/**
 * The labels on one thing, and the means to change them. libraryId is the library the thing belongs
 * to, whose shared labels it can carry; name says which thing it is.
 */
export function LabelPicker({
  kind,
  targetId,
  libraryId,
  name,
}: {
  kind: LabelKind;
  targetId: string;
  libraryId?: string | undefined;
  name: string;
}) {
  const { t } = useTranslation();
  const panel = useId();
  const [open, setOpen] = useState(false);
  const on = useLabelsOn(kind, targetId);
  const all = useLabels();
  const role = useLibraries().data?.find((l) => l.id === libraryId)?.role;
  const mayShare = role !== undefined && role !== "read";
  const changed = useLabelsChanged();
  const at = (id: string) => ({ params: { path: { id, kind, target_id: targetId } } });

  const toggle = useMutation({
    mutationFn: async ({ id, apply }: { id: string; apply: boolean }) => {
      const { error } = apply ? await api.PUT(path, at(id)) : await api.DELETE(path, at(id));
      if (error) throw new Error(problemMessage(error));
    },
    onSettled: changed,
  });

  const [draft, setDraft] = useState("");
  const [color, setColor] = useState<LabelColor>("gray");
  const [shared, setShared] = useState(false);
  const create = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/v1/labels", {
        body: { name: draft, color, ...(shared && libraryId ? { library_id: libraryId } : {}) },
      });
      if (!data) throw new Error(problemMessage(error));
      const applied = await api.PUT(path, at(data.id));
      if (applied.error) throw new Error(problemMessage(applied.error));
    },
    onSuccess: () => setDraft(""),
    onSettled: changed,
  });

  const applied = new Set(on.data?.map((l) => l.id));
  const offered = all.data?.filter((l) => maySee(l, libraryId)) ?? [];
  const error = toggle.error ?? create.error;
  const box = (label: Label) => (
    <label key={label.id} className="flex min-w-0 items-center gap-2">
      <input
        type="checkbox"
        aria-label={label.name}
        checked={applied.has(label.id)}
        disabled={toggle.isPending || (Boolean(label.library_id) && !mayShare)}
        onChange={(e) => toggle.mutate({ id: label.id, apply: e.target.checked })}
      />
      <LabelDot color={label.color} />
      <span className="truncate">{label.name}</span>
      {label.library_id && <span className="text-xs text-subtle">{t("labels.shared")}</span>}
    </label>
  );

  return (
    <div className="flex min-w-0 flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        {on.data?.map((l) => (
          <LabelChip key={l.id} label={l} />
        ))}
        <button
          type="button"
          className="text-sm text-accent underline"
          aria-expanded={open}
          aria-controls={panel}
          aria-label={t("labels.of", { name })}
          onClick={() => setOpen(!open)}
        >
          {t("labels.edit")}
        </button>
      </div>
      {open && (
        <div
          id={panel}
          className="flex flex-col gap-3 rounded-xl border border-line bg-surface p-3"
        >
          {offered.length > 0 && (
            <fieldset className="grid gap-2 sm:grid-cols-2">
              <legend className="sr-only">{t("labels.of", { name })}</legend>
              {offered.map(box)}
            </fieldset>
          )}
          <form
            className="flex flex-wrap items-center gap-2"
            onSubmit={(e: FormEvent) => {
              e.preventDefault();
              create.mutate();
            }}
          >
            <LabelFields
              nameLabel={t("labels.new")}
              name={draft}
              color={color}
              onName={setDraft}
              onColor={setColor}
            />
            {mayShare && (
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={shared}
                  onChange={(e) => setShared(e.target.checked)}
                />
                {t("labels.share")}
              </label>
            )}
            <button type="submit" className={secondary} disabled={create.isPending}>
              {t("labels.create")}
            </button>
          </form>
          {error && <p role="alert">{error.message}</p>}
        </div>
      )}
    </div>
  );
}
