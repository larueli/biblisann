import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";

// Everything about reading sits under the "reading" key, so one change refreshes every screen.

export function useReadingList(status: "to_read" | "reading", limit: number) {
  return useQuery({
    queryKey: ["reading", "list", status, limit],
    queryFn: async () => {
      const { data } = await api.GET("/v1/me/reading", { params: { query: { status, limit } } });
      if (!data) throw new Error("reading failed");
      return data;
    },
  });
}

export function useStats() {
  return useQuery({
    queryKey: ["reading", "stats"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/me/stats");
      if (!data) throw new Error("stats failed");
      return data;
    },
  });
}

export function useReadingChanged(workId?: string) {
  const qc = useQueryClient();
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: ["reading"] }),
      qc.invalidateQueries({ queryKey: workId ? ["work-state", workId] : ["work-state"] }),
    ]);
}
