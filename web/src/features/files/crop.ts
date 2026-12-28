/** The part of a picture to keep, as fractions of its width and height. */
export type Crop = { x: number; y: number; w: number; h: number };
export type Corner = "start" | "end";

export const whole: Crop = { x: 0, y: 0, w: 1, h: 1 };

// The smallest side that can still be grabbed again.
const smallest = 0.05;

const between = (v: number, low: number, high: number) => Math.min(high, Math.max(low, v));

/** Moves the top left ("start") or bottom right ("end") corner; the other one stays. */
export function moveCorner(c: Crop, corner: Corner, dx: number, dy: number): Crop {
  if (corner === "start") {
    const right = c.x + c.w;
    const bottom = c.y + c.h;
    const x = between(c.x + dx, 0, right - smallest);
    const y = between(c.y + dy, 0, bottom - smallest);
    return { x, y, w: right - x, h: bottom - y };
  }
  return { ...c, w: between(c.w + dx, smallest, 1 - c.x), h: between(c.h + dy, smallest, 1 - c.y) };
}
