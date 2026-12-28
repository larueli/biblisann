import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import { primary, secondary } from "../../app/ui";

/** What is left of a copy's page once it is removed: the way back, and the way to undo. */
export function Removed({ copyId, onRestored }: { copyId: string; onRestored: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const restore = useMutation({
    mutationFn: async () => {
      const { response, error } = await api.POST("/v1/instances/{id}/restore", {
        params: { path: { id: copyId } },
      });
      if (!response.ok) throw new Error(problemMessage(error));
    },
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["instances"] }),
        qc.invalidateQueries({ queryKey: ["shelf"] }),
      ]);
      onRestored();
    },
  });
  return (
    <main className="flex flex-col items-start gap-3">
      <p role="status">{t("copy.removed")}</p>
      <button
        type="button"
        className={primary}
        disabled={restore.isPending}
        onClick={() => restore.mutate()}
      >
        {t("copy.undo")}
      </button>
      <Link to="/library" className={secondary}>
        {t("book.back")}
      </Link>
      {restore.isError && <p role="alert">{restore.error.message}</p>}
    </main>
  );
}
