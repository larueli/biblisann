/** The long edge a vision model needs to read a spine; the server bounds it the same way. */
const edge = 2048;

/**
 * A photo turned upright and made small enough to send. Phones store rotation beside the pixels,
 * and the server drops everything but the pixels, so it is applied here. It can be turned further,
 * by quarter turns clockwise, and cropped to a part given as fractions of the turned picture.
 */
export async function shrink(
  file: Blob,
  options: {
    turns?: number;
    crop?: { x: number; y: number; w: number; h: number };
    edge?: number;
  } = {},
): Promise<Blob> {
  const { turns = 0, crop = { x: 0, y: 0, w: 1, h: 1 }, edge: longest = edge } = options;
  const image = await createImageBitmap(file, { imageOrientation: "from-image" });
  const sideways = turns % 2 !== 0;
  const width = sideways ? image.height : image.width;
  const height = sideways ? image.width : image.height;
  const scale = Math.min(1, longest / Math.max(width * crop.w, height * crop.h));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(width * crop.w * scale));
  canvas.height = Math.max(1, Math.round(height * crop.h * scale));
  const context = canvas.getContext("2d");
  if (context) {
    context.scale(scale, scale);
    // to the middle of the turned picture, seen from the corner of the part kept
    context.translate(width * (0.5 - crop.x), height * (0.5 - crop.y));
    context.rotate((turns * Math.PI) / 2);
    context.drawImage(image, -image.width / 2, -image.height / 2);
  }
  image.close();
  return new Promise((resolve, reject) =>
    canvas.toBlob(
      (blob) => (blob ? resolve(blob) : reject(new Error("unreadable picture"))),
      "image/jpeg",
      0.85,
    ),
  );
}
