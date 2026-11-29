import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, problemMessage } from "../../api/client";
import { muted, secondary } from "../../app/ui";

export function AdminJobs() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const list = useQuery({
    queryKey: ["admin-jobs"],
    queryFn: async () => {
      const { data, error, response } = await api.GET("/v1/admin/jobs");
      if (!response.ok) throw new Error(problemMessage(error));
      return data ?? [];
    },
  });
  const start = useMutation({
    mutationFn: async (kind: string) => {
      const { error, response } = await api.POST("/v1/admin/jobs/{kind}/run", {
        params: { path: { kind }, header: { "Idempotency-Key": crypto.randomUUID() } },
      });
      if (!response.ok) throw new Error(problemMessage(error));
    },
  });
  const failed = useQuery({
    queryKey: ["failed-notifications"],
    queryFn: async () => {
      const { data, error, response } = await api.GET("/v1/admin/jobs/notifications/failed");
      if (!response.ok) throw new Error(problemMessage(error));
      return data ?? [];
    },
  });
  const retry = useMutation({
    mutationFn: async (id: number) => {
      const { response, error } = await api.POST("/v1/admin/jobs/notifications/{id}/retry", {
        params: { path: { id }, header: { "Idempotency-Key": crypto.randomUUID() } },
      });
      if (!response.ok) throw new Error(problemMessage(error));
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["failed-notifications"] }),
  });
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-lg font-semibold">{t("adminJobs.title")}</h2>
      <p className={muted}>{t("adminJobs.help")}</p>
      {list.isError && <p role="alert">{list.error.message}</p>}
      {list.data?.map((job) => (
        <div key={job.kind} className="flex flex-wrap items-center gap-2">
          <span>{t(`adminJobs.names.${job.kind}`)}</span>
          <button
            type="button"
            className={secondary}
            disabled={!job.available || start.isPending}
            onClick={() => start.mutate(job.kind)}
          >
            {job.available ? t("adminJobs.start") : t("adminJobs.unavailable")}
          </button>
        </div>
      ))}
      {start.isSuccess && <p role="status">{t("adminJobs.started")}</p>}
      {start.isError && <p role="alert">{start.error.message}</p>}
      <h3 className="font-semibold">{t("adminJobs.failedNotifications")}</h3>
      <p className={muted}>{t("adminJobs.retryWarning")}</p>
      {failed.isError && <p role="alert">{failed.error.message}</p>}
      {failed.data?.length === 0 && <p>{t("adminJobs.noneFailed")}</p>}
      {failed.data?.map((job) => (
        <div key={job.id} className="flex flex-wrap items-center gap-2">
          <span>{t("adminJobs.notification", { id: job.id })}</span>
          {job.attempted_at && (
            <time dateTime={job.attempted_at}>{new Date(job.attempted_at).toLocaleString()}</time>
          )}
          <button
            type="button"
            className={secondary}
            disabled={retry.isPending}
            onClick={() => retry.mutate(job.id)}
          >
            {t("adminJobs.retry")}
          </button>
        </div>
      ))}
      {retry.isSuccess && <p role="status">{t("adminJobs.started")}</p>}
      {retry.isError && <p role="alert">{retry.error.message}</p>}
    </section>
  );
}
