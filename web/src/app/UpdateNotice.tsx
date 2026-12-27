import { useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { secondary } from "./ui";

// An installed app keeps running the version it started with until it is told to load the new one.
let load: (() => void) | null = null;
const listeners = new Set<() => void>();

export function offerUpdate(apply: () => void) {
  load = apply;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function UpdateNotice() {
  const { t } = useTranslation();
  const apply = useSyncExternalStore(subscribe, () => load);
  if (!apply) return null;
  return (
    <div
      role="status"
      className="fixed inset-x-3 top-3 z-20 mx-auto flex max-w-md items-center justify-between gap-3 rounded-xl border border-line bg-surface p-3 shadow-lg"
    >
      <span>{t("app.update")}</span>
      <button type="button" className={secondary} onClick={apply}>
        {t("app.reload")}
      </button>
    </div>
  );
}
