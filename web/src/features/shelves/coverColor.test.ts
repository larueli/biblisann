import { describe, expect, it } from "vitest";
import { readableUnderWhite } from "./coverColor";

/** WCAG contrast of white on an `rgb(r g b)` colour. */
function contrast(color: string): number {
  const [r, g, b] = (color.match(/\d+/g) ?? []).map((v) => {
    const c = Number(v) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 1.05 / (0.2126 * (r ?? 0) + 0.7152 * (g ?? 0) + 0.0722 * (b ?? 0) + 0.05);
}

describe("readableUnderWhite", () => {
  it("darkens light colours until white lettering reads on them", () => {
    const light: [number, number, number][] = [
      [255, 255, 255],
      [250, 230, 40],
      [120, 200, 220],
    ];
    for (const color of light) {
      expect(contrast(readableUnderWhite(...color))).toBeGreaterThanOrEqual(4.5);
    }
  });
  it("leaves dark colours as they are", () => {
    expect(readableUnderWhite(30, 40, 80)).toBe("rgb(30 40 80)");
  });
});
