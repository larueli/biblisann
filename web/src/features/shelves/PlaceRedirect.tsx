import { useQuery } from "@tanstack/react-query";
import { Navigate, useParams } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { useLibraries } from "../library/useLibraries";

export async function findPlaceLibrary(libraryIds: string[], placeId: string) {
  for (const id of libraryIds) {
    const { data } = await api.GET("/v1/libraries/{id}/places", { params: { path: { id } } });
    if (data?.some((p) => p.id === placeId)) return id;
  }
  return null;
}

/** Opening a place label with the phone camera lands here: go on to scanning in that place. */
export function PlaceRedirect() {
  const { t } = useTranslation();
  const { placeId } = useParams({ from: "/p/$placeId" });
  const libraries = useLibraries();
  const ids = libraries.data?.map((l) => l.id);
  const found = useQuery({
    queryKey: ["place-library", placeId, ids],
    enabled: ids !== undefined,
    queryFn: () => findPlaceLibrary(ids ?? [], placeId),
  });
  if (found.data)
    return (
      <Navigate
        to="/scan/$libraryId"
        params={{ libraryId: found.data }}
        search={{ place: placeId }}
      />
    );
  if (found.data === null) return <p role="alert">{t("shelves.unknownLabel")}</p>;
  return <p aria-busy="true" />;
}
