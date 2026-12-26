import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import type { components } from "../../api/schema";
import { secondary } from "../../app/ui";

/** A copy added from its title and author stays marked until someone says it is the right book. */
export function ToCheck({
  copy,
  canEdit,
}: {
  copy: components["schemas"]["InstanceBody"];
  canEdit: boolean;
}) {
  const { t } = useTranslation();
  const queries = useQueryClient();
  const confirm = useMutation({
    mutationFn: async () => {
      // The update replaces the copy, so everything known about it goes back.
      const { data, error } = await api.PUT("/v1/instances/{id}", {
        params: { path: { id: copy.id } },
        body: {
          edition_id: copy.edition_id,
          ...(copy.place_id ? { place_id: copy.place_id } : {}),
          kind: copy.kind,
          condition: copy.condition,
          notes: copy.notes,
          ...(copy.acquired_on ? { acquired_on: copy.acquired_on } : {}),
          to_check: false,
        },
      });
      if (!data) throw new Error(problemMessage(error));
    },
    onSuccess: () =>
      Promise.all([
        queries.invalidateQueries({ queryKey: ["instance", copy.id] }),
        queries.invalidateQueries({ queryKey: ["instances", copy.library_id] }),
      ]),
  });
  return (
    <div className="flex flex-wrap items-center gap-3 rounded-xl border border-line bg-surface p-3">
      <p className="min-w-0 flex-1">{t("book.toCheck")}</p>
      {canEdit && (
        <button
          type="button"
          className={secondary}
          disabled={confirm.isPending}
          onClick={() => confirm.mutate()}
        >
          {t("book.confirm")}
        </button>
      )}
      {confirm.isError && <p role="alert">{confirm.error.message}</p>}
    </div>
  );
}
