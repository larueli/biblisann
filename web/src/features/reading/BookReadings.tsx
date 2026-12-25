import { useMutation, useQuery } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage, type Schemas } from "../../api/client";
import { field, muted, primary, secondary } from "../../app/ui";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "../../components/ui/dialog";
import { useReadingDates } from "./dates";
import { useReadingChanged } from "./queries";

type Entry = Schemas["HistoryItem"];
/** An entry being edited, or "new" for a past reading being recorded. */
type Target = Entry | "new";

/** Every time I read this book, each entry editable. */
export function BookReadings({ workId }: { workId: string }) {
  const { t } = useTranslation();
  const dates = useReadingDates();
  const [target, setTarget] = useState<Target | null>(null);
  const history = useQuery({
    queryKey: ["reading", "work", workId],
    queryFn: async () => {
      const { data } = await api.GET("/v1/me/readings", {
        params: { query: { work_id: workId, limit: 200 } },
      });
      if (!data) throw new Error("history failed");
      return data.items;
    },
  });
  if (history.isError) return <p role="alert">{t("history.failed")}</p>;
  if (!history.data) return null;
  return (
    <div className="flex flex-col gap-2">
      {history.data.length > 0 && (
        <ul className="flex flex-col divide-y divide-line">
          {history.data.map((e) => (
            <li key={e.id} className="flex items-center justify-between gap-3 py-2">
              <span className="flex min-w-0 flex-col">
                <span>{t(`book.statuses.${e.status}`)}</span>
                <span className={muted}>{dates(e)}</span>
              </span>
              <button type="button" className={secondary} onClick={() => setTarget(e)}>
                {t("history.edit")}
              </button>
            </li>
          ))}
        </ul>
      )}
      <button type="button" className={`${secondary} self-start`} onClick={() => setTarget("new")}>
        {t("history.add")}
      </button>
      <Dialog open={target !== null} onOpenChange={(open) => !open && setTarget(null)}>
        {target && (
          <DialogContent>
            <ReadingForm workId={workId} target={target} close={() => setTarget(null)} />
          </DialogContent>
        )}
      </Dialog>
    </div>
  );
}

function ReadingForm({
  workId,
  target,
  close,
}: {
  workId: string;
  target: Target;
  close: () => void;
}) {
  const { t } = useTranslation();
  const changed = useReadingChanged(workId);
  const entry = target === "new" ? undefined : target;
  const [status, setStatus] = useState<"read" | "abandoned">("read");
  const [started, setStarted] = useState(entry?.started_on ?? "");
  const [finished, setFinished] = useState(entry?.finished_on ?? "");
  const [deleting, setDeleting] = useState(false);
  const open = entry?.status === "reading";

  const done = async () => {
    await changed();
    close();
  };
  const save = useMutation({
    mutationFn: async () => {
      const body = {
        ...(started ? { started_on: started } : {}),
        ...(finished ? { finished_on: finished } : {}),
      };
      const { error } = entry
        ? await api.PUT("/v1/me/readings/{id}", { params: { path: { id: entry.id } }, body })
        : await api.POST("/v1/works/{id}/readings", {
            params: { path: { id: workId } },
            body: { status, ...body },
          });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: done,
  });
  const remove = useMutation({
    mutationFn: async (id: string) => {
      const { error } = await api.DELETE("/v1/me/readings/{id}", { params: { path: { id } } });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: done,
  });
  const error = save.error ?? remove.error;

  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <DialogTitle className="text-lg font-semibold">
        {t(entry ? "history.editTitle" : "history.add")}
      </DialogTitle>
      <DialogDescription className={muted}>{t("history.datesHint")}</DialogDescription>
      {!entry && (
        <label className="flex flex-col gap-1 text-sm">
          {t("history.outcome")}
          <select
            className={field}
            value={status}
            onChange={(e) => setStatus(e.target.value as "read" | "abandoned")}
          >
            <option value="read">{t("book.statuses.read")}</option>
            <option value="abandoned">{t("book.statuses.abandoned")}</option>
          </select>
        </label>
      )}
      <label className="flex flex-col gap-1 text-sm">
        {t("history.startedOn")}
        <input
          type="date"
          className={field}
          value={started}
          max={finished || undefined}
          onChange={(e) => setStarted(e.target.value)}
        />
      </label>
      {!open && (
        <label className="flex flex-col gap-1 text-sm">
          {t(
            (entry?.status ?? status) === "abandoned" ? "history.stoppedOn" : "history.finishedOn",
          )}
          <input
            type="date"
            className={field}
            value={finished}
            min={started || undefined}
            onChange={(e) => setFinished(e.target.value)}
          />
        </label>
      )}
      {error && <p role="alert">{error.message}</p>}
      <div className="flex flex-wrap items-center justify-between gap-2">
        {entry && !deleting && (
          <button type="button" className={secondary} onClick={() => setDeleting(true)}>
            {t("history.delete")}
          </button>
        )}
        {entry && deleting && (
          <Button
            type="button"
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => remove.mutate(entry.id)}
          >
            {t("history.confirmDelete")}
          </Button>
        )}
        <span className="ml-auto flex gap-2">
          <button type="button" className={secondary} onClick={close}>
            {t("history.cancel")}
          </button>
          <button type="submit" className={primary} disabled={save.isPending}>
            {t("book.save")}
          </button>
        </span>
      </div>
    </form>
  );
}
