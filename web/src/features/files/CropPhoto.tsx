import { type KeyboardEvent, type PointerEvent, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { primary, secondary } from "../../app/ui";
import { type Corner, type Crop, moveCorner, whole } from "./crop";

const step = 0.02;
const arrows: Record<string, [number, number]> = {
  ArrowLeft: [-step, 0],
  ArrowRight: [step, 0],
  ArrowUp: [0, -step],
  ArrowDown: [0, step],
};

/** A photo with a frame to drag over the part to keep, and a button to turn it. */
export function CropPhoto({
  photo,
  busy,
  onTurn,
  onUse,
  onCancel,
}: {
  photo: Blob;
  /** Another picture is being made: nothing to act on until it shows. */
  busy: boolean;
  onTurn: () => void;
  onUse: (crop: Crop) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [url, setUrl] = useState("");
  const [crop, setCrop] = useState(whole);
  const image = useRef<HTMLImageElement>(null);
  const last = useRef({ x: 0, y: 0 });
  useEffect(() => {
    const made = URL.createObjectURL(photo);
    setUrl(made);
    return () => URL.revokeObjectURL(made);
  }, [photo]);

  const grab = (e: PointerEvent<HTMLButtonElement>) => {
    e.currentTarget.setPointerCapture(e.pointerId);
    last.current = { x: e.clientX, y: e.clientY };
  };
  const drag = (corner: Corner) => (e: PointerEvent<HTMLButtonElement>) => {
    const box = image.current?.getBoundingClientRect();
    if (!box?.width || !e.currentTarget.hasPointerCapture(e.pointerId)) return;
    const dx = (e.clientX - last.current.x) / box.width;
    const dy = (e.clientY - last.current.y) / box.height;
    last.current = { x: e.clientX, y: e.clientY };
    setCrop((c) => moveCorner(c, corner, dx, dy));
  };
  const nudge = (corner: Corner) => (e: KeyboardEvent) => {
    const by = arrows[e.key];
    if (!by) return;
    e.preventDefault();
    setCrop((c) => moveCorner(c, corner, ...by));
  };
  const handle = (corner: Corner, x: number, y: number) => (
    <button
      type="button"
      aria-label={t(`files.corner_${corner}`)}
      onPointerDown={grab}
      onPointerMove={drag(corner)}
      onKeyDown={nudge(corner)}
      style={{ left: `${x * 100}%`, top: `${y * 100}%` }}
      className="absolute size-8 -translate-x-1/2 -translate-y-1/2 touch-none rounded-full border-2 border-white bg-accent/80 shadow"
    />
  );
  const percent = (v: number) => `${v * 100}%`;

  return (
    <fieldset className="flex flex-col items-start gap-3">
      <legend className="pb-2 text-sm">{t("files.cropHelp")}</legend>
      <div className="p-4">
        <div className="relative inline-block">
          <img ref={image} src={url || undefined} alt="" className="block max-h-96 max-w-full" />
          <div className="pointer-events-none absolute inset-0 overflow-hidden">
            <div
              className="absolute border-2 border-white shadow-[0_0_0_100vmax_rgb(0_0_0/0.55)]"
              style={{
                left: percent(crop.x),
                top: percent(crop.y),
                width: percent(crop.w),
                height: percent(crop.h),
              }}
            />
          </div>
          {handle("start", crop.x, crop.y)}
          {handle("end", crop.x + crop.w, crop.y + crop.h)}
        </div>
      </div>
      <div className="flex flex-wrap gap-2">
        <button type="button" className={primary} disabled={busy} onClick={() => onUse(crop)}>
          {t("files.usePhoto")}
        </button>
        <button type="button" className={secondary} disabled={busy} onClick={onTurn}>
          {t("files.turn")}
        </button>
        <button type="button" className={secondary} disabled={busy} onClick={onCancel}>
          {t("files.cancel")}
        </button>
      </div>
    </fieldset>
  );
}
