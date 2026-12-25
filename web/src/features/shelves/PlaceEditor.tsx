import { useMutation, useQueryClient } from "@tanstack/react-query";
import QRCode from "qrcode";
import { type FormEvent, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage, type Schemas } from "../../api/client";
import { field, muted, primary, secondary } from "../../app/ui";
import { orderPlaces, subtreeIds } from "./placeTree";

type Place = Schemas["PlaceBody"];

/** Label content: a link into the app, so any phone camera can open it and the scanner can read it. */
function placeUrl(id: string): string {
  return `${window.location.origin}/p/${id}`;
}

function QrLabel({ place }: { place: Place }) {
  const [svg, setSvg] = useState("");
  useEffect(() => {
    void QRCode.toString(placeUrl(place.id), {
      type: "svg",
      margin: 1,
      errorCorrectionLevel: "M",
    }).then(setSvg);
  }, [place.id]);
  return (
    <figure className="print-label inline-flex flex-col items-center gap-1 self-start border border-slate-400 bg-white p-2 text-black">
      {/* biome-ignore lint/security/noDangerouslySetInnerHtml: SVG generated locally by the qrcode library from a UUID URL */}
      <div className="h-28 w-28" dangerouslySetInnerHTML={{ __html: svg }} />
      <figcaption className="text-center text-sm font-medium">{place.name}</figcaption>
    </figure>
  );
}

/** A new place, at the top level or inside `parentId`. */
export function AddPlace({
  libraryId,
  parentId,
  label,
  onAdded,
}: {
  libraryId: string;
  parentId?: string | undefined;
  label: string;
  onAdded?: (place: Place) => void;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const create = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/v1/libraries/{id}/places", {
        params: { path: { id: libraryId } },
        body: { name, ...(parentId ? { parent_id: parentId } : {}) },
      });
      if (!data) throw new Error(problemMessage(error));
      return data;
    },
    onSuccess: async (place) => {
      setName("");
      await qc.invalidateQueries({ queryKey: ["places", libraryId] });
      onAdded?.(place);
    },
  });
  return (
    <form
      className="flex flex-wrap gap-2"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <input
        className={`${field} min-w-0 flex-1`}
        required
        value={name}
        onChange={(e) => setName(e.target.value)}
        placeholder={label}
        aria-label={label}
      />
      <button type="submit" className={primary}>
        {t("places.create")}
      </button>
      {create.isError && (
        <p role="alert" className="w-full text-sm">
          {create.error.message}
        </p>
      )}
    </form>
  );
}

function Inventory({ placeId }: { placeId: string }) {
  const { t } = useTranslation();
  const [scanned, setScanned] = useState("");
  const inventory = useMutation({
    mutationFn: async () => {
      const isbns = scanned.split(/[\s,;]+/).filter(Boolean);
      const { data, error } = await api.POST("/v1/places/{id}/inventory", {
        params: { path: { id: placeId } },
        body: { isbns },
      });
      if (!data) throw new Error(problemMessage(error));
      return data;
    },
  });
  const result = inventory.data;
  return (
    <div className="flex flex-col gap-2">
      <h3 className="font-semibold">{t("places.inventory")}</h3>
      <p className={muted}>{t("places.inventoryHelp")}</p>
      <textarea
        className={field}
        rows={3}
        value={scanned}
        onChange={(e) => setScanned(e.target.value)}
        aria-label={t("places.scannedIsbns")}
      />
      <button
        type="button"
        className={`${secondary} self-start`}
        onClick={() => inventory.mutate()}
      >
        {t("places.check")}
      </button>
      {inventory.isError && <p role="alert">{inventory.error.message}</p>}
      {result && (
        <div className="text-sm">
          <p>{t("places.found", { count: result.found.length })}</p>
          {result.missing.length > 0 && (
            <p className="font-semibold">
              {t("places.missing")}: {result.missing.join("; ")}
            </p>
          )}
          {result.unexpected.length > 0 && (
            <p>
              {t("places.unexpected")}: {result.unexpected.join(", ")}
            </p>
          )}
          {result.unscannable.length > 0 && (
            <p>
              {t("places.unscannable")}: {result.unscannable.join("; ")}
            </p>
          )}
        </div>
      )}
    </div>
  );
}

/** Everything about one place: its name, where it is, what is inside, its label and inventory. */
export function PlaceEditor({
  libraryId,
  place,
  places,
  onShow,
}: {
  libraryId: string;
  place: Place;
  places: Place[];
  /** Show another place (a new one inside this one, or the parent once this one is gone). */
  onShow: (id: string) => void;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [name, setName] = useState(place.name);
  const [parent, setParent] = useState(place.parent_id ?? "");
  const [confirming, setConfirming] = useState(false);
  const inside = subtreeIds(places, place.id);
  const refresh = () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: ["places", libraryId] }),
      qc.invalidateQueries({ queryKey: ["shelf", libraryId] }),
    ]);

  const save = useMutation({
    mutationFn: async () => {
      const { error, response } = await api.PUT("/v1/places/{id}", {
        params: { path: { id: place.id } },
        body: {
          name,
          kind: place.kind,
          position: place.position,
          ...(parent ? { parent_id: parent } : {}),
        },
      });
      if (!response.ok) throw new Error(problemMessage(error));
    },
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await api.DELETE("/v1/places/{id}", {
        params: { path: { id: place.id } },
      });
      if (!response.ok) throw new Error(problemMessage(error));
    },
    onSuccess: async () => {
      onShow(place.parent_id ?? "");
      await refresh();
    },
  });

  return (
    <section
      aria-label={t("places.edit")}
      className="flex flex-col gap-5 rounded-xl border border-line bg-surface p-4"
    >
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <label className="flex min-w-0 flex-1 flex-col gap-1 text-sm">
          {t("places.name")}
          <input
            className={field}
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1 text-sm">
          {t("places.parent")}
          <select className={field} value={parent} onChange={(e) => setParent(e.target.value)}>
            <option value="">{t("places.noParent")}</option>
            {orderPlaces(places)
              .filter((e) => !inside.has(e.place.id))
              .map((e) => (
                <option key={e.place.id} value={e.place.id}>
                  {e.path}
                </option>
              ))}
          </select>
        </label>
        <button type="submit" className={primary}>
          {t("places.save")}
        </button>
        {save.isError && (
          <p role="alert" className="w-full text-sm">
            {save.error.message}
          </p>
        )}
      </form>
      <AddPlace
        libraryId={libraryId}
        parentId={place.id}
        label={t("places.addInside")}
        onAdded={() => onShow(place.id)}
      />
      <div className="flex flex-col gap-2">
        <QrLabel place={place} />
        <button type="button" className={`${secondary} self-start`} onClick={() => window.print()}>
          {t("places.print")}
        </button>
      </div>
      <Inventory placeId={place.id} />
      <div className="flex flex-col gap-2 border-t border-line pt-4">
        {confirming ? (
          <>
            <p className="text-sm">{t("places.deleteWarning", { name: place.name })}</p>
            <div className="flex gap-2">
              <button type="button" className={primary} onClick={() => remove.mutate()}>
                {t("places.confirmDelete")}
              </button>
              <button type="button" className={secondary} onClick={() => setConfirming(false)}>
                {t("places.keep")}
              </button>
            </div>
          </>
        ) : (
          <button
            type="button"
            className={`${secondary} self-start`}
            onClick={() => setConfirming(true)}
          >
            {t("places.delete")}
          </button>
        )}
        {remove.isError && <p role="alert">{remove.error.message}</p>}
      </div>
    </section>
  );
}
