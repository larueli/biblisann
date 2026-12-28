// Runs PaddleOCR's text detection and recognition models on one picture, away from the screen's
// thread. Everything it loads comes from this server: no other network is needed.
import * as ort from "onnxruntime-web/wasm";
import detectionUrl from "./models/det.onnx?url";
import dictionaryUrl from "./models/dict.json?url";
import recognitionUrl from "./models/rec.onnx?url";
import { type Box, decodeLine, textBoxes } from "./ocr";

// Threads would need cross-origin isolation, which the app does not ask for.
ort.env.wasm.numThreads = 1;

const longestSide = 960;
const lineHeight = 48;
const minScore = 0.6;

/** The area of the picture drawn at width × height, as the BGR planes the models take. */
function tensor(
  picture: ImageBitmap,
  area: Box,
  width: number,
  height: number,
  mean: number[],
  std: number[],
) {
  const canvas = new OffscreenCanvas(width, height);
  const context = canvas.getContext("2d");
  if (!context) throw new Error("no canvas");
  context.fillStyle = "#fff";
  context.fillRect(0, 0, width, height);
  context.drawImage(
    picture,
    area.x0,
    area.y0,
    area.x1 - area.x0,
    area.y1 - area.y0,
    0,
    0,
    width,
    height,
  );
  const rgba = context.getImageData(0, 0, width, height).data;
  const planes = new Float32Array(3 * width * height);
  for (let i = 0; i < width * height; i++)
    for (let c = 0; c < 3; c++)
      planes[c * width * height + i] =
        ((rgba[4 * i + 2 - c] ?? 0) / 255 - (mean[c] ?? 0)) / (std[c] ?? 1);
  return new ort.Tensor("float32", planes, [1, 3, height, width]);
}

async function run(session: ort.InferenceSession, input: ort.Tensor) {
  const out = await session.run({ [session.inputNames[0] ?? "x"]: input });
  const result = out[session.outputNames[0] ?? ""];
  if (!result) throw new Error("no output");
  return { data: result.data as Float32Array, dims: result.dims };
}

async function read(file: Blob): Promise<string[]> {
  const [detection, recognition, dictionary] = await Promise.all([
    ort.InferenceSession.create(detectionUrl),
    ort.InferenceSession.create(recognitionUrl),
    fetch(dictionaryUrl).then((r) => r.json() as Promise<string[]>),
  ]);
  const picture = await createImageBitmap(file);
  const whole = { x0: 0, y0: 0, x1: picture.width, y1: picture.height };
  const scale = Math.min(1, longestSide / Math.max(picture.width, picture.height));
  // The detection model wants sides that are multiples of 32.
  const side = (length: number) => Math.max(32, Math.round((length * scale) / 32) * 32);
  const width = side(picture.width);
  const height = side(picture.height);
  const map = await run(
    detection,
    tensor(picture, whole, width, height, [0.485, 0.456, 0.406], [0.229, 0.224, 0.225]),
  );
  const lines: string[] = [];
  for (const box of textBoxes(map.data, width, height)) {
    const area = {
      x0: (box.x0 * picture.width) / width,
      y0: (box.y0 * picture.height) / height,
      x1: (box.x1 * picture.width) / width,
      y1: (box.y1 * picture.height) / height,
    };
    const wide = Math.ceil((lineHeight * (area.x1 - area.x0)) / (area.y1 - area.y0));
    const lineWidth = Math.min(1600, Math.max(16, wide));
    const scores = await run(
      recognition,
      tensor(picture, area, lineWidth, lineHeight, [0.5, 0.5, 0.5], [0.5, 0.5, 0.5]),
    );
    const line = decodeLine(scores.data, scores.dims[1] ?? 0, scores.dims[2] ?? 0, dictionary);
    if (line.text && line.score >= minScore) lines.push(line.text);
  }
  return lines;
}

self.onmessage = async (event: MessageEvent<Blob>) => {
  try {
    self.postMessage({ lines: await read(event.data) });
  } catch (error) {
    self.postMessage({ error: String(error) });
  }
};
