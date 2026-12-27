// The arithmetic around the two PaddleOCR models: which areas of the picture hold text, and what
// the recognition model's scores spell. Kept apart from the models so that it can be tested.

export interface Box {
  x0: number;
  y0: number;
  x1: number;
  y1: number;
}

// The detection model's own settings (PostProcess in its inference.yml).
const textThreshold = 0.2;
const boxThreshold = 0.4;
const unclip = 1.4;

/**
 * The boxes around likely text in the detection model's map. Each patch is grown, as the model
 * marks only the core of the letters. Upright boxes are enough for a cover held roughly straight.
 */
export function textBoxes(prob: Float32Array, width: number, height: number): Box[] {
  const seen = new Uint8Array(width * height);
  const boxes: Box[] = [];
  const likely = (i: number) => (prob[i] ?? 0) > textThreshold;
  for (let start = 0; start < width * height; start++) {
    if (seen[start] || !likely(start)) continue;
    seen[start] = 1;
    const patch = [start];
    let x0 = width;
    let y0 = height;
    let x1 = 0;
    let y1 = 0;
    let sum = 0;
    let count = 0;
    for (let p = patch.pop(); p !== undefined; p = patch.pop()) {
      const x = p % width;
      const y = (p - x) / width;
      x0 = Math.min(x0, x);
      x1 = Math.max(x1, x + 1);
      y0 = Math.min(y0, y);
      y1 = Math.max(y1, y + 1);
      sum += prob[p] ?? 0;
      count++;
      for (const q of [x > 0 ? p - 1 : -1, x < width - 1 ? p + 1 : -1, p - width, p + width]) {
        if (q < 0 || q >= width * height || seen[q] || !likely(q)) continue;
        seen[q] = 1;
        patch.push(q);
      }
    }
    const w = x1 - x0;
    const h = y1 - y0;
    if (w < 3 || h < 3 || sum / count < boxThreshold) continue;
    const grow = (w * h * unclip) / (2 * (w + h));
    boxes.push({
      x0: Math.max(0, x0 - grow),
      y0: Math.max(0, y0 - grow),
      x1: Math.min(width, x1 + grow),
      y1: Math.min(height, y1 + grow),
    });
  }
  return readingOrder(boxes);
}

/** Rows from the top; within a row, from the left. Words of one row are rarely exactly level. */
export function readingOrder<B extends Box>(boxes: B[]): B[] {
  const rows: B[][] = [];
  for (const box of [...boxes].sort((a, b) => a.y0 + a.y1 - (b.y0 + b.y1))) {
    const row = rows.at(-1);
    const first = row?.[0];
    if (row && first && (box.y0 + box.y1) / 2 < first.y1) row.push(box);
    else rows.push([box]);
  }
  return rows.flatMap((row) => row.sort((a, b) => a.x0 - b.x0));
}

/**
 * The text the recognition model saw, from its scores (one row of `classes` per step): at each step
 * the best class, without repeats or blanks. Class 0 is the blank, then the dictionary, then space.
 */
export function decodeLine(data: Float32Array, steps: number, classes: number, dict: string[]) {
  let text = "";
  let last = 0;
  let sum = 0;
  let count = 0;
  for (let step = 0; step < steps; step++) {
    let best = 0;
    for (let c = 1; c < classes; c++)
      if ((data[step * classes + c] ?? 0) > (data[step * classes + best] ?? 0)) best = c;
    if (best !== 0 && best !== last) {
      text += dict[best - 1] ?? " ";
      sum += data[step * classes + best] ?? 0;
      count++;
    }
    last = best;
  }
  return { text: text.trim(), score: count ? sum / count : 0 };
}
