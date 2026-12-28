// Downloads the two PaddleOCR models (Apache-2.0) used to read book covers, so that they are built
// into the app and nothing is fetched from elsewhere when it runs. Each archive is checked against
// a fixed SHA-256.
import { createHash } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";

const base =
  "https://paddle-model-ecology.bj.bcebos.com/paddlex/official_inference_model/paddle3.0.0";
const models = [
  {
    out: "det",
    name: "PP-OCRv6_tiny_det_onnx_infer.tar",
    sha256: "ff6ab415b0a6e0c488550f2fb5d5046f1719848df220b2dc21b56402a65bc05d",
  },
  {
    out: "rec",
    name: "PP-OCRv6_tiny_rec_onnx_infer.tar",
    sha256: "1e13b22717b1edd89d4cde4fda272b6c17d5b505c97c2baea99da1a3a2d54b29",
  },
];
const dir = new URL("../src/features/scan/cover/models/", import.meta.url);
const stamp = new URL("stamp", dir);
const wanted = models.map((m) => m.sha256).join("\n");

/** The files of an uncompressed tar, by base name. */
function untar(data) {
  const files = new Map();
  for (let at = 0; at + 512 <= data.length && data[at] !== 0; ) {
    const header = data.subarray(at, at + 512);
    const text = (from, to) => header.subarray(from, to).toString().replace(/\0.*$/s, "").trim();
    const size = Number.parseInt(text(124, 136) || "0", 8);
    files.set(text(0, 100).split("/").pop(), data.subarray(at + 512, at + 512 + size));
    at += 512 + Math.ceil(size / 512) * 512;
  }
  return files;
}

/** The character list of the recognition model, from the YAML that comes with it. */
function dictionary(yaml) {
  const [, list] = yaml.split("character_dict:\n");
  const characters = [];
  for (const line of (list ?? "").split("\n")) {
    if (!line.startsWith("  - ")) break;
    const value = line.slice(4);
    if (value.length > 1 && value.startsWith("'"))
      characters.push(value.slice(1, -1).replaceAll("''", "'"));
    else if (value.length > 1 && value.startsWith('"')) characters.push(JSON.parse(value));
    else characters.push(value);
  }
  if (characters.length !== 6904) throw new Error(`unexpected dictionary: ${characters.length}`);
  return characters;
}

if ((await readFile(stamp, "utf8").catch(() => "")) !== wanted) {
  await mkdir(dir, { recursive: true });
  for (const model of models) {
    const response = await fetch(`${base}/${model.name}`, { signal: AbortSignal.timeout(300_000) });
    if (!response.ok) throw new Error(`${model.name}: HTTP ${response.status}`);
    const archive = Buffer.from(await response.arrayBuffer());
    const found = createHash("sha256").update(archive).digest("hex");
    if (found !== model.sha256) throw new Error(`${model.name}: SHA-256 is ${found}`);
    const files = untar(archive);
    const onnx = files.get("inference.onnx");
    const settings = files.get("inference.yml");
    if (!onnx || !settings) throw new Error(`${model.name}: incomplete archive`);
    await writeFile(new URL(`${model.out}.onnx`, dir), onnx);
    if (model.out === "rec")
      await writeFile(new URL("dict.json", dir), JSON.stringify(dictionary(settings.toString())));
  }
  await writeFile(stamp, wanted);
}
