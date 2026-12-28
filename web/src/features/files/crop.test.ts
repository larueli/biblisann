import { describe, expect, it } from "vitest";
import { moveCorner, whole } from "./crop";

const rounded = (c: object) =>
  Object.fromEntries(Object.entries(c).map(([k, v]) => [k, Math.round(v * 100) / 100]));

describe("moveCorner", () => {
  it("moves one corner and leaves the opposite one", () => {
    expect(rounded(moveCorner(whole, "start", 0.2, 0.1))).toEqual({
      x: 0.2,
      y: 0.1,
      w: 0.8,
      h: 0.9,
    });
    expect(rounded(moveCorner(whole, "end", -0.5, -0.25))).toEqual({ x: 0, y: 0, w: 0.5, h: 0.75 });
  });

  it("stays inside the picture and never closes up", () => {
    expect(rounded(moveCorner(whole, "start", -1, 2))).toEqual({ x: 0, y: 0.95, w: 1, h: 0.05 });
    expect(rounded(moveCorner(whole, "end", -2, 1))).toEqual({ x: 0, y: 0, w: 0.05, h: 1 });
  });
});
