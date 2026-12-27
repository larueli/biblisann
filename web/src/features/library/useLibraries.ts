import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, problemMessage, type Schemas } from "../../api/client";
import type { paths } from "../../api/schema";
import { recall, remember } from "../../offline/remember";

export function useLibraries() {
  return useQuery({
    queryKey: ["libraries"],
    // Remembered so that the scan entry still has a library with no network.
    queryFn: async () => {
      try {
        const { data } = await api.GET("/v1/libraries");
        if (data) {
          remember("libraries", data);
          return data;
        }
      } catch {
        /* no network */
      }
      const known = recall<Schemas["LibraryBody"][]>("libraries");
      if (!known) throw new Error("libraries request failed");
      return known;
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

export type InstanceFilters = NonNullable<
  paths["/v1/libraries/{id}/instances"]["get"]["parameters"]["query"]
>;

/** A library page by page, narrowed and ordered. */
export function useInstances(libraryId: string, filters: InstanceFilters) {
  return useInfiniteQuery({
    queryKey: ["instances", libraryId, filters],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const { data } = await api.GET("/v1/libraries/{id}/instances", {
        params: {
          path: { id: libraryId },
          query: { ...filters, ...(pageParam ? { cursor: pageParam } : {}), limit: 100 },
        },
      });
      if (!data) throw new Error("instances request failed");
      return data;
    },
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}
