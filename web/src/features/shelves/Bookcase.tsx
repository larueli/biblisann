import { useQuery } from "@tanstack/react-query";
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
  selected,
  onSelect,
}: {
  item: Item;
  selected: boolean;
  onSelect: () => void;
}) {
  const s = spine(item.id, item.title, item.pages);
  const cover = useCoverColor(item.cover_id ? `/v1/covers/${item.cover_id}?thumb=1` : undefined);
  return (
    <button
      type="button"
      draggable
      onDragStart={(e) => e.dataTransfer.setData("text/plain", item.id)}
      onClick={onSelect}
      aria-label={item.title}
      aria-pressed={selected}
      title={`${item.title}${item.authors.length ? ` — ${item.authors.join(", ")}` : ""}`}
      style={{ width: s.width, height: s.height, background: cover ?? spineColor(s.hue) }}
      className={`shrink-0 overflow-hidden rounded-t-sm border-x border-black/30 font-display text-[11px] leading-none text-white ${
        selected ? "-translate-y-2 outline-2 outline-offset-1 outline-accent" : ""
      }`}
    >
      <span
        className="block max-h-full overflow-hidden text-ellipsis whitespace-nowrap p-1"
        style={{ writingMode: "vertical-rl" }}
      >
        {item.title}
      </span>
    </button>
  );
}

/** One board and the books standing on it, as spines. It accepts dropped books. */
export function Board({
  libraryId,
  placeId,
  label,
  onOpen,
  selected,
  onSelect,
  onDropBook,
}: {
  libraryId: string;
  placeId: string | null;
  label: string;
  /** Set on a layer, to look into it on its own. */
  onOpen?: (() => void) | undefined;
  selected: string | null;
  onSelect: (i: Item) => void;
  onDropBook: (instanceId: string, placeId: string | null) => void;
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
      <h2 className="px-2 pt-2 text-sm font-semibold">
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
          <Spine key={i.id} item={i} selected={selected === i.id} onSelect={() => onSelect(i)} />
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
