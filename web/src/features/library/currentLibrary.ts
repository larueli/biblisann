import { useSyncExternalStore } from "react";
import { useLibraries } from "./useLibraries";

// The library chosen on the library screen is also the one the navigation scans into. It is kept in
// localStorage so it survives a reload; an id the account cannot see any more is ignored.
const key = "biblisann.library";
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function chooseLibrary(id: string) {
  localStorage.setItem(key, id);
  for (const listener of listeners) listener();
}

export function useCurrentLibrary(): string | null {
  const chosen = useSyncExternalStore(subscribe, () => localStorage.getItem(key));
  const libraries = useLibraries().data;
  return libraries?.find((l) => l.id === chosen)?.id ?? libraries?.[0]?.id ?? null;
}
