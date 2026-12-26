import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, problemMessage } from "../../api/client";

export function useLibraries() {
  return useQuery({
    queryKey: ["libraries"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/libraries");
      if (!data) throw new Error("libraries request failed");
      return data;
    },
  });
}

export function useCreateLibrary() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (name: string) => {
      const { data, error } = await api.POST("/v1/libraries", { body: { name } });
      if (!data) throw new Error(problemMessage(error));
      return data;
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["libraries"] }),
  });
}

/** A library page by page: searches return their best matches in one go. */
export function useInstances(libraryId: string, q: string, labelId = "") {
  return useInfiniteQuery({
    queryKey: ["instances", libraryId, q, labelId],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const { data } = await api.GET("/v1/libraries/{id}/instances", {
        params: {
          path: { id: libraryId },
          query: {
            ...(q ? { q } : {}),
            ...(labelId ? { label_id: labelId } : {}),
            ...(pageParam ? { cursor: pageParam } : {}),
            limit: 100,
          },
        },
      });
      if (!data) throw new Error("instances request failed");
      return data;
    },
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}
