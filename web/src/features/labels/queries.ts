import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Schemas } from "../../api/client";

export type Label = Schemas["LabelBody"];
export type LabelColor = Label["color"];
export type LabelKind = "works" | "authors" | "series" | "places" | "lists";

export const colors: LabelColor[] = [
  "gray",
  "red",
  "orange",
  "amber",
  "green",
  "teal",
  "blue",
  "purple",
  "pink",
];

/** Everything about labels sits under the "labels" key. */
export function useLabels() {
  return useQuery({
    queryKey: ["labels"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/labels");
      if (!data) throw new Error("labels failed");
      return data;
    },
  });
}

export function useLabelsOn(kind: LabelKind, targetId: string) {
  return useQuery({
    queryKey: ["labels", "on", kind, targetId],
    queryFn: async () => {
      const { data } = await api.GET("/v1/targets/{kind}/{target_id}/labels", {
        params: { path: { kind, target_id: targetId } },
      });
      if (!data) throw new Error("labels failed");
      return data;
    },
  });
}

/** A change to labels also changes what a filtered library shows. */
export function useLabelsChanged() {
  const qc = useQueryClient();
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: ["labels"] }),
      qc.invalidateQueries({ queryKey: ["instances"] }),
    ]);
}

/** Members who may edit a library manage its shared labels; the server has the last word. */
export const maySee = (label: Label, libraryId: string | undefined) =>
  !label.library_id || label.library_id === libraryId;
