import { describe, expect, it } from "vitest";
import { orderPlaces, subtreeIds } from "./placeTree";

const places = [
  { id: "study", name: "Study" },
  { id: "top", name: "Top", parent_id: "case" },
  { id: "living", name: "Living room" },
  { id: "case", name: "Bookcase", parent_id: "living" },
];

describe("orderPlaces", () => {
  it("lists each place after its parent, with the way to it", () => {
    expect(orderPlaces(places).map((e) => [e.place.id, e.depth, e.path])).toEqual([
      ["living", 0, "Living room"],
      ["case", 1, "Living room › Bookcase"],
      ["top", 2, "Living room › Bookcase › Top"],
      ["study", 0, "Study"],
    ]);
  });

  it("orders neighbours by position, then by name with numbers in counting order", () => {
    const shelves = [
      { id: "10", name: "Shelf 10", position: 0 },
      { id: "first", name: "Top", position: -1 },
      { id: "2", name: "Shelf 2", position: 0 },
    ];
    expect(orderPlaces(shelves).map((e) => e.place.id)).toEqual(["first", "2", "10"]);
  });
});

describe("subtreeIds", () => {
  it("holds a place and everything inside it", () => {
    expect(subtreeIds(places, "living")).toEqual(new Set(["living", "case", "top"]));
    expect(subtreeIds(places, "top")).toEqual(new Set(["top"]));
  });
});
