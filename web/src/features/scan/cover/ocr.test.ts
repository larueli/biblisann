import { describe, expect, it } from "vitest";
import { decodeLine, readingOrder, textBoxes } from "./ocr";

describe("textBoxes", () => {
  const map = (w: number, h: number, ...rects: [number, number, number, number, number][]) => {
    const prob = new Float32Array(w * h);
    for (const [x, y, width, height, value] of rects)
      for (let j = y; j < y + height; j++) prob.fill(value, j * w + x, j * w + x + width);
    return prob;
  };

  it("finds each patch of likely text, grown around its core", () => {
    const boxes = textBoxes(map(100, 60, [10, 10, 40, 10, 0.9], [60, 40, 20, 8, 0.9]), 100, 60);
    expect(boxes).toHaveLength(2);
    // Grown by area × 1.4 / perimeter: 40 × 10 × 1.4 / 100 = 5.6
    expect(boxes[0]?.x0).toBeCloseTo(4.4);
    expect(boxes[0]?.x1).toBeCloseTo(55.6);
  });

  it("ignores specks and faint patches", () => {
    expect(textBoxes(map(50, 50, [5, 5, 2, 2, 0.9], [20, 20, 20, 10, 0.3]), 50, 50)).toEqual([]);
  });
});

describe("readingOrder", () => {
  it("reads rows from the top, and words of one row from the left", () => {
    const word = (x0: number, y0: number) => ({ x0, y0, x1: x0 + 30, y1: y0 + 10 });
    expect(readingOrder([word(50, 10), word(5, 40), word(5, 12)])).toEqual([
      word(5, 12),
      word(50, 10),
      word(5, 40),
    ]);
  });
});

describe("decodeLine", () => {
  const dict = ["a", "b"];
  // Classes: 0 is "nothing", then the dictionary, then the space.
  const steps = (...best: number[]) => {
    const data = new Float32Array(best.length * 4);
    best.forEach((c, i) => {
      data[i * 4 + c] = 0.8;
    });
    return decodeLine(data, best.length, 4, dict);
  };

  it("drops repeats and gaps, and keeps a doubled letter split by a gap", () => {
    const line = steps(1, 1, 0, 1, 3, 2, 0);
    expect(line.text).toBe("aa b");
    expect(line.score).toBeCloseTo(0.8);
  });

  it("scores nothing read as zero", () => {
    expect(steps(0, 0)).toEqual({ text: "", score: 0 });
  });
});
