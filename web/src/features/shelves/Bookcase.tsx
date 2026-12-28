import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api, type Schemas } from "../../api/client";
import { muted } from "../../app/ui";
import { useCoverColor } from "./coverColor";
import { spine, spineColor } from "./spine";

export type Item = Schemas["InstanceListItem"];

// The API returns at most this many books for one place.
const shelfLimit = 200;

function Spine({
  item,
  photos,
  selected,
  onSelect,
}: {
  item: Item;
  photos: boolean;
  selected: boolean;
  onSelect: () => void;
}) {
  const s = spine(item.id, item.title, item.pages);
  const cover = useCoverColor(item.cover_id ? `/v1/covers/${item.cover_id}?thumb=1` : undefined);
  const [broken, setBroken] = useState("");
  const photo = photos && item.spine_id !== broken ? item.spine_id : undefined;
  return (
    <button
      type="button"
      draggable
      onDragStart={(e) => e.dataTransfer.setData("text/plain", item.id)}
      onClick={onSelect}
      aria-label={item.title}
      aria-pressed={selected}
      title={`${item.title}${item.authors.length ? ` — ${item.authors.join(", ")}` : ""}`}
      style={{
        // A photo keeps its own proportions, at the height the drawing would have.
        width: photo ? undefined : s.width,
        height: s.height,
        background: cover ?? spineColor(s.hue),
      }}
      className={`shrink-0 overflow-hidden rounded-t-sm border-x border-black/30 font-display text-[11px] leading-none text-white ${
        selected ? "-translate-y-2 outline-2 outline-offset-1 outline-accent" : ""
      }`}
    >
      {photo ? (
        <img
          src={`/v1/files/${photo}/content`}
          alt=""
          loading="lazy"
          draggable={false}
          onError={() => setBroken(photo)}
          className="h-full w-auto min-w-3 max-w-20 object-cover"
        />
      ) : (
        <span
          className="block max-h-full overflow-hidden text-ellipsis whitespace-nowrap p-1"
          style={{ writingMode: "vertical-rl" }}
        >
          {item.title}
        </span>
      )}
    </button>
  );
}

type Place = Schemas["PlaceBody"];

type BoardActions = {
  libraryId: string;
  /** Draw the books that have one with the photo of their spine. */
  photos: boolean;
  selected: string | null;
  onSelect: (i: Item) => void;
  onDropBook: (instanceId: string, placeId: string | null) => void;
};

/**
 * A place drawn as a bookcase: one row for each place inside it, then what stands on the place
 * itself. A place inside that holds places too, such as a bookcase in a room, gets its own case.
 */
export function Case({
  place,
  places,
  onOpen,
  ...actions
}: BoardActions & {
  place: Place;
  /** Every place of the library, in the order to draw them. */
  places: Place[];
  /** Look into one of the places inside on its own. */
  onOpen: (id: string) => void;
}) {
  const { t } = useTranslation();
  const inside = places.filter((p) => p.parent_id === place.id);
  const holdsPlaces = (p: Place) => places.some((c) => c.parent_id === p.id);
  return (
    // A room holding bookcases is not one itself: only the innermost cases are framed in wood.
    <div
      className={
        inside.some(holdsPlaces)
          ? "flex flex-col gap-4"
          : "rounded-lg border-x-[10px] border-t-[10px] border-amber-800 bg-surface dark:border-amber-900"
      }
    >
      {inside.map((p) =>
        holdsPlaces(p) ? (
          <section key={p.id} aria-label={p.name}>
            <h2 className="px-2 pb-1 font-semibold">
              <button
                type="button"
                className="underline-offset-4 hover:underline"
                onClick={() => onOpen(p.id)}
              >
                {p.name}
              </button>
            </h2>
            <Case {...actions} place={p} places={places} onOpen={onOpen} />
          </section>
        ) : (
          <Board
            key={p.id}
            {...actions}
            placeId={p.id}
            label={p.name}
            onOpen={() => onOpen(p.id)}
          />
        ),
      )}
      <Board
        key={place.id}
        {...actions}
        placeId={place.id}
        label={inside.length > 0 ? t("shelves.onTop", { name: place.name }) : place.name}
        // Alone in the case, the board would only repeat the name above it.
        quiet={inside.length === 0}
      />
    </div>
  );
}

/** One board and the books standing on it, as spines. It accepts dropped books. */
export function Board({
  libraryId,
  placeId,
  label,
  onOpen,
  quiet,
  photos,
  selected,
  onSelect,
  onDropBook,
}: BoardActions & {
  placeId: string | null;
  label: string;
  /** Set on a layer, to look into it on its own. */
  onOpen?: (() => void) | undefined;
  /** Keep the label for screen readers only. */
  quiet?: boolean;
}) {
  const { t } = useTranslation();
  const items = useQuery({
    queryKey: ["shelf", libraryId, placeId],
    queryFn: async () => {
      const { data } = await api.GET("/v1/libraries/{id}/instances", {
        params: {
          path: { id: libraryId },
          query: placeId
            ? { place_id: placeId, limit: shelfLimit }
            : { unplaced: true, limit: shelfLimit },
        },
      });
      if (!data) throw new Error("shelf failed");
      return data.items ?? [];
    },
  });
  return (
    <section
      aria-label={label}
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        e.preventDefault();
        const id = e.dataTransfer.getData("text/plain");
        if (id) onDropBook(id, placeId);
      }}
    >
      <h2 className={quiet ? "sr-only" : "px-2 pt-2 text-sm font-semibold"}>
        {onOpen ? (
          <button type="button" className="underline-offset-4 hover:underline" onClick={onOpen}>
            {label}
          </button>
        ) : (
          label
        )}
      </h2>
      <div
        className={`flex items-end gap-px overflow-x-auto border-b-[10px] border-amber-800 px-2 pt-3 dark:border-amber-900 ${
          items.data?.length ? "min-h-48" : "min-h-16"
        }`}
      >
        {items.data?.map((i) => (
          <Spine
            key={i.id}
            item={i}
            photos={photos}
            selected={selected === i.id}
            onSelect={() => onSelect(i)}
          />
        ))}
        {items.data?.length === 0 && (
          <span className={`${muted} self-center p-2`}>{t("shelves.empty")}</span>
        )}
        {items.isError && (
          <span role="alert" className="self-center p-2 text-sm">
            {t("shelves.failed")}
          </span>
        )}
      </div>
      {items.data?.length === shelfLimit && (
        <p className={`${muted} px-2 py-1`}>{t("shelves.truncated", { count: shelfLimit })}</p>
      )}
    </section>
  );
}
