import { useMutation } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import { field, muted, primary, secondary } from "../../app/ui";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "../../components/ui/dialog";
import { useLibraries } from "../library/useLibraries";
import { LabelChip } from "./LabelChip";
import { LabelFields } from "./LabelFields";
import { type Label, type LabelColor, useLabels, useLabelsChanged } from "./queries";

export function LabelsPage() {
  const { t } = useTranslation();
  const labels = useLabels();
  const libraries = useLibraries();
  const changed = useLabelsChanged();
  const [removing, setRemoving] = useState<Label | null>(null);
  const remove = useMutation({
    mutationFn: async (id: string) => {
      const { error } = await api.DELETE("/v1/labels/{id}", { params: { path: { id } } });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: () => setRemoving(null),
    onSettled: changed,
  });

  return (
    <main className="flex flex-col gap-4">
      <h1 className="text-3xl">{t("labels.title")}</h1>
      <p className={muted}>{t("labels.help")}</p>
      {labels.isError && <p role="alert">{t("labels.failed")}</p>}
      <NewLabel />
      {labels.data?.length === 0 && <p className={muted}>{t("labels.none")}</p>}
      <ul className="flex flex-col divide-y divide-line rounded-xl border border-line bg-surface px-3 empty:hidden">
        {labels.data?.map((l) => {
          const library = libraries.data?.find((lib) => lib.id === l.library_id);
          return (
            <Row
              key={l.id}
              label={l}
              owner={l.library_id ? (library?.name ?? t("labels.shared")) : t("labels.private")}
              editable={!l.library_id || (library !== undefined && library.role !== "read")}
              onRemove={() => setRemoving(l)}
            />
          );
        })}
      </ul>
      <Dialog open={removing !== null} onOpenChange={(open) => !open && setRemoving(null)}>
        {removing && (
          <DialogContent>
            <DialogTitle className="text-lg font-semibold">{t("labels.deleteTitle")}</DialogTitle>
            <DialogDescription>
              {t("labels.deleteWarning", { name: removing.name })}
            </DialogDescription>
            {remove.isError && <p role="alert">{remove.error.message}</p>}
            <div className="flex justify-end gap-2">
              <button type="button" className={secondary} onClick={() => setRemoving(null)}>
                {t("labels.cancel")}
              </button>
              <button
                type="button"
                className={primary}
                disabled={remove.isPending}
                onClick={() => remove.mutate(removing.id)}
              >
                {t("labels.confirmDelete")}
              </button>
            </div>
          </DialogContent>
        )}
      </Dialog>
    </main>
  );
}

function Row({
  label,
  owner,
  editable,
  onRemove,
}: {
  label: Label;
  owner: string;
  editable: boolean;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const changed = useLabelsChanged();
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState(label.name);
  const [color, setColor] = useState<LabelColor>(label.color);
  const save = useMutation({
    mutationFn: async () => {
      const { error } = await api.PATCH("/v1/labels/{id}", {
        params: { path: { id: label.id } },
        body: { name, color },
      });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: () => setEditing(false),
    onSettled: changed,
  });
  return (
    <li className="flex flex-col gap-2 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <LabelChip label={label} />
        <span className={`${muted} mr-auto`}>{owner}</span>
        {editable && (
          <>
            <button
              type="button"
              className={secondary}
              aria-expanded={editing}
              aria-label={t("labels.editOne", { name: label.name })}
              onClick={() => {
                setName(label.name);
                setColor(label.color);
                setEditing(!editing);
              }}
            >
              {t("labels.edit")}
            </button>
            <button
              type="button"
              className={secondary}
              aria-label={t("labels.deleteOne", { name: label.name })}
              onClick={onRemove}
            >
              {t("labels.delete")}
            </button>
          </>
        )}
      </div>
      {editing && (
        <form
          className="flex flex-wrap items-center gap-2"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <LabelFields
            nameLabel={t("labels.name")}
            name={name}
            color={color}
            onName={setName}
            onColor={setColor}
          />
          <button type="submit" className={primary} disabled={save.isPending}>
            {t("labels.save")}
          </button>
          {save.isError && <p role="alert">{save.error.message}</p>}
        </form>
      )}
    </li>
  );
}

function NewLabel() {
  const { t } = useTranslation();
  const libraries = useLibraries();
  const changed = useLabelsChanged();
  const [name, setName] = useState("");
  const [color, setColor] = useState<LabelColor>("gray");
  const [libraryId, setLibraryId] = useState("");
  const create = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/v1/labels", {
        body: { name, color, ...(libraryId ? { library_id: libraryId } : {}) },
      });
      if (!data) throw new Error(problemMessage(error));
    },
    onSuccess: () => setName(""),
    onSettled: changed,
  });
  const shareable = libraries.data?.filter((l) => l.role !== "read") ?? [];
  return (
    <form
      className="flex flex-wrap items-center gap-2"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <LabelFields
        nameLabel={t("labels.new")}
        name={name}
        color={color}
        onName={setName}
        onColor={setColor}
      />
      <select
        className={`${field} sm:w-auto`}
        aria-label={t("labels.owner")}
        value={libraryId}
        onChange={(e) => setLibraryId(e.target.value)}
      >
        <option value="">{t("labels.private")}</option>
        {shareable.map((l) => (
          <option key={l.id} value={l.id}>
            {l.name}
          </option>
        ))}
      </select>
      <button type="submit" className={primary} disabled={create.isPending}>
        {t("labels.create")}
      </button>
      {create.isError && <p role="alert">{create.error.message}</p>}
    </form>
  );
}
