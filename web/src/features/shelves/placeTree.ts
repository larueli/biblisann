interface Node {
  id: string;
  name: string;
  parent_id?: string | undefined;
  position?: number | undefined;
}

// Shelves are told apart by their names: "Shelf 2" comes before "Shelf 10".
const byName = new Intl.Collator(undefined, { numeric: true });

/** Places as a flat list, in order, each after its parent, with its depth and the way to it. */
export function orderPlaces<P extends Node>(places: P[]) {
  const out: { place: P; depth: number; path: string }[] = [];
  const sorted = [...places].sort(
    (a, b) => (a.position ?? 0) - (b.position ?? 0) || byName.compare(a.name, b.name),
  );
  const walk = (parent: string | undefined, depth: number, above: string) => {
    for (const place of sorted) {
      if (place.parent_id !== parent) continue;
      const path = above ? `${above} › ${place.name}` : place.name;
      out.push({ place, depth, path });
      walk(place.id, depth + 1, path);
    }
  };
  walk(undefined, 0, "");
  return out;
}

/** The places around one, outermost first. */
export function ancestors<P extends Node>(places: P[], id: string): P[] {
  const byId = new Map(places.map((p) => [p.id, p]));
  const above: P[] = [];
  let parent = byId.get(id)?.parent_id;
  while (parent) {
    const place = byId.get(parent);
    if (!place) break;
    above.unshift(place);
    parent = place.parent_id;
  }
  return above;
}

/** A place's name in a menu, set in by its level. Menus drop ordinary leading spaces. */
export function indented(entry: { place: Node; depth: number }): string {
  return "\u00a0\u00a0\u00a0".repeat(entry.depth) + entry.place.name;
}

/** A place and every place inside it: where it cannot be moved, and what deleting it removes. */
export function subtreeIds(places: Node[], id: string): Set<string> {
  const ids = new Set([id]);
  for (const entry of orderPlaces(places))
    if (entry.place.parent_id && ids.has(entry.place.parent_id)) ids.add(entry.place.id);
  return ids;
}
