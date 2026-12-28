import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage, type Schemas } from "../../api/client";
import { field, muted, secondary } from "../../app/ui";
import { EmptyState } from "../../components/EmptyState";
import { ShelvesIcon } from "../../components/icons";
import { Attachments } from "../files/Attachments";
import { LabelPicker } from "../labels/LabelPicker";
import { useCurrentLibrary } from "../library/currentLibrary";
import { canRefresh } from "../library/RefreshButtons";
import { useLibraries } from "../library/useLibraries";
import { Board, Case, type Item } from "./Bookcase";
import { Path, PlaceCards } from "./Levels";
import { AddPlace, PlaceEditor } from "./PlaceEditor";
import { ancestors, indented, orderPlaces } from "./placeTree";

type Place = Schemas["PlaceBody"];

// A choice of this device, like the theme.
const photosKey = "biblisann.spinePhotos";

export function ShelvesPage() {
  const libraryId = useCurrentLibrary();
  // Remounting on a library change drops the selection made in the previous one.
  return libraryId ? <Shelves key={libraryId} libraryId={libraryId} /> : <NoLibrary />;
}

function NoLibrary() {
  const { t } = useTranslation();
  return (
    <main className="flex flex-col gap-4">
      <h1 className="text-3xl">{t("shelves.title")}</h1>
      <EmptyState icon={<ShelvesIcon />} message={t("shelves.noLibrary")}>
        <Link to="/library" className={secondary}>
          {t("nav.library")}
        </Link>
      </EmptyState>
    </main>
  );
}

function Shelves({ libraryId }: { libraryId: string }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const canEdit = canRefresh(useLibraries().data?.find((l) => l.id === libraryId)?.role);
  const places = useQuery({
    queryKey: ["places", libraryId],
    queryFn: async () => {
      const { data } = await api.GET("/v1/libraries/{id}/places", {
        params: { path: { id: libraryId } },
      });
      if (!data) throw new Error("places failed");
      return data;
    },
  });
  // The place on screen is in the address, so that the phone's back button goes up again.
  const { place: placeId } = useSearch({ strict: false }) as { place?: string };
  const navigate = useNavigate();
  const [editing, setEditing] = useState(false);
  const [adding, setAdding] = useState(false);
  const [selected, setSelected] = useState<Item | null>(null);
  const [photos, setPhotos] = useState(() => localStorage.getItem(photosKey) !== "off");
  const togglePhotos = () => {
    localStorage.setItem(photosKey, photos ? "off" : "on");
    setPhotos(!photos);
  };
  const all: Place[] = places.data ?? [];
  const ordered = orderPlaces(all);
  const inOrder = ordered.map((e) => e.place);
  const current = all.find((p) => p.id === placeId);
  const show = (id: string) => {
    void navigate({ to: "/shelves", search: id ? { place: id } : {} });
    setAdding(false);
    setEditing(false);
  };

  const move = useMutation({
    mutationFn: async ({ item, to }: { item: Item; to: string | null }) => {
      const { error, response } = await api.PUT("/v1/instances/{id}", {
        params: { path: { id: item.id } },
        body: {
          edition_id: item.edition_id,
          kind: item.kind,
          condition: item.condition,
          notes: item.notes,
          ...(to ? { place_id: to } : {}),
          ...(item.acquired_on ? { acquired_on: item.acquired_on } : {}),
        },
      });
      if (!response.ok) throw new Error(problemMessage(error));
    },
    onSuccess: async () => {
      setSelected(null);
      await qc.invalidateQueries({ queryKey: ["shelf", libraryId] });
    },
  });
  const drop = (instanceId: string, to: string | null) => {
    const item = qc
      .getQueriesData<Item[]>({ queryKey: ["shelf", libraryId] })
      .flatMap(([, books]) => books ?? [])
      .find((i) => i.id === instanceId);
    if (item && item.place_id !== (to ?? undefined)) move.mutate({ item, to });
  };
  const board = {
    libraryId,
    photos,
    selected: selected?.id ?? null,
    onSelect: setSelected,
    onDropBook: drop,
  };

  return (
    <main className="flex flex-col gap-4">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-3xl">{t("shelves.title")}</h1>
        <div className="flex flex-wrap justify-end gap-2">
          <button
            type="button"
            className={`${secondary} aria-pressed:border-accent aria-pressed:text-accent`}
            aria-pressed={photos}
            onClick={togglePhotos}
          >
            {t("shelves.photos")}
          </button>
          {all.length > 0 && (
            <button
              type="button"
              className={secondary}
              aria-expanded={adding}
              onClick={() => setAdding(!adding)}
            >
              {t("shelves.newPlace")}
            </button>
          )}
        </div>
      </div>
      {places.isError && <p role="alert">{t("shelves.failed")}</p>}
      {places.data && all.length === 0 && (
        <EmptyState icon={<ShelvesIcon />} message={t("shelves.noPlaces")}>
          <AddPlace libraryId={libraryId} label={t("places.name")} />
        </EmptyState>
      )}
      {all.length > 0 && (
        <Path above={ancestors(all, current?.id ?? "")} current={current} onShow={show} />
      )}
      {adding && (
        <AddPlace
          key={current?.id ?? ""}
          libraryId={libraryId}
          parentId={current?.id}
          label={t(current ? "places.addInside" : "places.name")}
          onAdded={() => setAdding(false)}
        />
      )}
      {!current && <PlaceCards places={inOrder} onShow={show} />}
      {current && (
        <>
          <div className="flex items-center justify-between gap-2">
            <h2 className="min-w-0 truncate text-2xl">{current.name}</h2>
            <button
              type="button"
              className={secondary}
              aria-expanded={editing}
              onClick={() => setEditing(!editing)}
            >
              {t("places.edit")}
            </button>
          </div>
          {editing && (
            <PlaceEditor
              key={`${current.id}:${current.name}:${current.parent_id}`}
              libraryId={libraryId}
              place={current}
              places={all}
              onShow={show}
            />
          )}
          {/* Siblings need distinct keys, or React leaves old ones on screen. */}
          <div key={`labels:${current.id}`} className="flex items-start gap-2">
            <span className={muted}>{t("labels.title")}</span>
            <LabelPicker
              kind="places"
              targetId={current.id}
              libraryId={libraryId}
              name={current.name}
            />
          </div>
          <Case
            key={`case:${current.id}`}
            {...board}
            place={current}
            places={inOrder}
            onOpen={show}
          />
          <p className={muted}>{t("shelves.hint")}</p>
          <Attachments key={`files:${current.id}`} kind="place" id={current.id} canEdit={canEdit} />
        </>
      )}
      <Board {...board} placeId={null} label={t("shelves.unplaced")} />
      {selected && (
        <section
          aria-live="polite"
          className="sticky bottom-20 z-10 flex flex-col gap-2 rounded-xl border border-line bg-surface p-3 shadow-lg md:bottom-4"
        >
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <h2 className="truncate text-lg font-semibold">{selected.title}</h2>
              <p className={`${muted} truncate`}>{selected.authors.join(", ")}</p>
            </div>
            <button type="button" className={secondary} onClick={() => setSelected(null)}>
              {t("shelves.close")}
            </button>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <label className="flex min-w-0 grow basis-72 items-center gap-2 text-sm">
              <span className="whitespace-nowrap">{t("shelves.moveTo")}</span>
              <select
                className={`${field} min-w-0 flex-1`}
                value={selected.place_id ?? ""}
                onChange={(e) => move.mutate({ item: selected, to: e.target.value || null })}
              >
                <option value="">{t("shelves.unplaced")}</option>
                {ordered.map((e) => (
                  <option key={e.place.id} value={e.place.id}>
                    {indented(e)}
                  </option>
                ))}
              </select>
            </label>
            <Link to="/book/$instanceId" params={{ instanceId: selected.id }} className={secondary}>
              {t("shelves.open")}
            </Link>
          </div>
        </section>
      )}
      {move.isError && <p role="alert">{move.error.message}</p>}
    </main>
  );
}
