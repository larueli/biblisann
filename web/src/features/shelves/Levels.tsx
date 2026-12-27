import { useTranslation } from "react-i18next";
import type { Schemas } from "../../api/client";
import { muted } from "../../app/ui";

type Place = Schemas["PlaceBody"];

const link = "underline-offset-4 hover:underline";

/** Where the shown place is: each level above it leads back there. */
export function Path({
  above,
  current,
  onShow,
}: {
  /** The places around the current one, outermost first. */
  above: Place[];
  current: Place | undefined;
  onShow: (id: string) => void;
}) {
  const { t } = useTranslation();
  const steps = [{ id: "", name: t("shelves.all") }, ...above, ...(current ? [current] : [])];
  return (
    <nav aria-label={t("shelves.path")}>
      <ol className="flex flex-wrap items-center gap-x-2 text-sm">
        {steps.map((step, i) => (
          <li key={step.id} className="flex min-w-0 items-center gap-2">
            {i > 0 && (
              <span aria-hidden="true" className={muted}>
                ›
              </span>
            )}
            {i === steps.length - 1 ? (
              <span aria-current="page" className="font-semibold">
                {step.name}
              </span>
            ) : (
              <button
                type="button"
                className={`${link} text-accent`}
                onClick={() => onShow(step.id)}
              >
                {step.name}
              </button>
            )}
          </li>
        ))}
      </ol>
    </nav>
  );
}

/** The top level: one card for each place that is inside no other. */
export function PlaceCards({
  places,
  onShow,
}: {
  /** Every place of the library, in the order to draw them. */
  places: Place[];
  onShow: (id: string) => void;
}) {
  return (
    <ul className="grid gap-3 sm:grid-cols-2">
      {places
        .filter((p) => !p.parent_id)
        .map((p) => (
          <li key={p.id}>
            <button
              type="button"
              aria-label={p.name}
              onClick={() => onShow(p.id)}
              className="flex h-full w-full flex-col items-start gap-1 rounded-xl border border-line bg-surface p-4 text-left hover:border-accent"
            >
              <span className="font-display text-xl font-semibold">{p.name}</span>
              <span className={muted}>
                {places
                  .filter((c) => c.parent_id === p.id)
                  .map((c) => c.name)
                  .join(", ")}
              </span>
            </button>
          </li>
        ))}
    </ul>
  );
}
