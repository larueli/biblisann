import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage, type Schemas } from "../../api/client";
import { muted, primary, secondary } from "../../app/ui";
import { shrink } from "../photo/shrink";
import { CropPhoto } from "./CropPhoto";
import type { Crop } from "./crop";

type Item = Schemas["FileBody"];
type Role = Item["role"];

const paths = { copy: "/v1/instances/{id}/files", place: "/v1/places/{id}/files" } as const;
const sides = ["back", "spine"] as const;
const content = (f: Item) => `/v1/files/${f.id}/content`;

// Only photographs: a drawing such as SVG is kept as the file it is.
const isPhoto = (chosen: File) => /^image\/(jpeg|png|gif|webp|heic|heif)$/.test(chosen.type);
// A cover is drawn small, the spine of a whole shelf at once.
const coverEdge = 1024;

/** A photo made small enough to send; what the browser cannot read goes as it is. */
async function prepare(chosen: File): Promise<Blob> {
  if (!isPhoto(chosen)) return chosen;
  try {
    return await shrink(chosen);
  } catch {
    return chosen;
  }
}

/** The pictures and files kept with a copy or a place. */
export function Attachments({
  kind,
  id,
  canEdit,
}: {
  kind: keyof typeof paths;
  id: string;
  canEdit: boolean;
}) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const [confirming, setConfirming] = useState("");
  const [cropping, setCropping] = useState<{
    chosen: File;
    role: Role;
    turns: number;
    photo: Blob;
  } | null>(null);
  const [turning, setTurning] = useState(false);
  const key = ["files", kind, id];
  const list = useQuery({
    queryKey: key,
    queryFn: async () => {
      const { data } = await api.GET(paths[kind], { params: { path: { id } } });
      if (!data) throw new Error("files failed");
      return data;
    },
  });
  const refresh = () => qc.invalidateQueries({ queryKey: key });
  const add = useMutation({
    mutationFn: async ({ chosen, role, ready }: { chosen: File; role: Role; ready?: Blob }) => {
      // A photo shrinks before the limit applies to it.
      const body = ready ?? (await prepare(chosen));
      if (body.size > (list.data?.max_bytes ?? 0)) throw new Error(t("files.tooLarge"));
      const { data, error } = await api.POST(paths[kind], {
        params: { path: { id }, query: { name: chosen.name, role } },
        // The body is the file itself, not JSON.
        body: body as unknown as string,
        bodySerializer: (b) => b,
        headers: { "Content-Type": "application/octet-stream" },
      });
      if (!data) throw new Error(problemMessage(error));
    },
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: async (fileId: string) => {
      const { response, error } = await api.DELETE("/v1/files/{id}", {
        params: { path: { id: fileId } },
      });
      if (!response.ok) throw new Error(problemMessage(error));
    },
    onSuccess: () => {
      setConfirming("");
      return refresh();
    },
  });

  // Shows the photo of a cover to crop; one the browser cannot read is sent as it is.
  const frame = async (chosen: File, role: Role, turns: number) => {
    setTurning(true);
    try {
      setCropping({ chosen, role, turns, photo: await shrink(chosen, { turns }) });
    } catch {
      setCropping(null);
      add.mutate({ chosen, role, ready: chosen });
    } finally {
      setTurning(false);
    }
  };
  const use = async (crop: Crop) => {
    if (!cropping) return;
    const { chosen, role, photo } = cropping;
    setCropping(null);
    add.mutate({ chosen, role, ready: await shrink(photo, { crop, edge: coverEdge }) });
  };

  const data = list.data;
  if (!data) return null;
  const adding = canEdit && data.max_bytes > 0;
  const files = data.items.filter((f) => f.role === "file");
  const covers = kind === "copy" ? sides : [];
  const hasCover = data.items.some((f) => f.role !== "file");
  if (!adding && data.items.length === 0) return null;

  const pick = (label: string, role: Role, accept?: string) => (
    <label className={`${secondary} cursor-pointer self-start`}>
      {label}
      <input
        type="file"
        className="sr-only"
        accept={accept}
        disabled={add.isPending}
        onChange={(e) => {
          const chosen = e.target.files?.[0];
          // The same file can be chosen again after a failure.
          e.target.value = "";
          if (!chosen) return;
          if (role !== "file" && isPhoto(chosen)) void frame(chosen, role, 0);
          else add.mutate({ chosen, role });
        }}
      />
    </label>
  );
  const removal = (f: Item, name: string) =>
    confirming === f.id ? (
      <span className="flex flex-wrap gap-2">
        <button type="button" className={primary} onClick={() => remove.mutate(f.id)}>
          {t("copy.confirmRemove")}
        </button>
        <button type="button" className={secondary} onClick={() => setConfirming("")}>
          {t("places.keep")}
        </button>
      </span>
    ) : (
      <button
        type="button"
        className="text-sm underline"
        aria-label={t("files.remove", { name })}
        onClick={() => setConfirming(f.id)}
      >
        {t("files.removeShort")}
      </button>
    );

  return (
    <section aria-label={t("files.title")} className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">{t("files.title")}</h2>
      {covers.length > 0 && (adding || hasCover) && (
        <div className="flex flex-wrap items-end gap-4">
          {covers.map((side) => {
            const picture = data.items.find((f) => f.role === side);
            return (
              <div key={side} className="flex flex-col items-start gap-2">
                {picture && (
                  <>
                    <a href={content(picture)} target="_blank" rel="noreferrer">
                      <img
                        src={content(picture)}
                        alt={t(`files.${side}`)}
                        className="h-44 max-w-40 rounded-lg border border-line object-contain"
                      />
                    </a>
                    {canEdit && removal(picture, t(`files.${side}`))}
                  </>
                )}
                {adding && pick(t(`files.add_${side}`), side, "image/*")}
              </div>
            );
          })}
        </div>
      )}
      {cropping && (
        <CropPhoto
          // A turned picture starts with its whole frame again.
          key={cropping.turns}
          busy={turning}
          photo={cropping.photo}
          onTurn={() => void frame(cropping.chosen, cropping.role, (cropping.turns + 1) % 4)}
          onUse={(crop) => void use(crop)}
          onCancel={() => setCropping(null)}
        />
      )}
      {files.length > 0 && (
        <ul className="flex flex-col gap-2">
          {files.map((f) => (
            <li key={f.id} className="flex flex-wrap items-center gap-3">
              <a href={content(f)} download={f.name} className="min-w-0 break-all underline">
                {f.name}
              </a>
              <span className={muted}>
                {new Intl.NumberFormat(i18n.language, {
                  style: "unit",
                  unit: "kilobyte",
                  maximumFractionDigits: 0,
                }).format(Math.max(1, f.size / 1000))}
              </span>
              {canEdit && removal(f, f.name)}
            </li>
          ))}
        </ul>
      )}
      {adding && pick(t("files.add"), "file")}
      {add.isPending && <p role="status">{t("files.sending")}</p>}
      {add.isError && <p role="alert">{add.error.message}</p>}
      {remove.isError && <p role="alert">{remove.error.message}</p>}
    </section>
  );
}
