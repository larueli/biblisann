/** The long edge a vision model needs to read a spine; the server bounds it the same way. */
const edge = 2048;

/**
 * A photo turned upright and made small enough to send. Phones store rotation beside the pixels,
 * and the server drops everything but the pixels, so it is applied here.
 */
export async function shrink(file: Blob): Promise<Blob> {
  const image = await createImageBitmap(file, { imageOrientation: "from-image" });
  const scale = Math.min(1, edge / Math.max(image.width, image.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(image.width * scale);
  canvas.height = Math.round(image.height * scale);
  canvas.getContext("2d")?.drawImage(image, 0, 0, canvas.width, canvas.height);
  image.close();
  return new Promise((resolve, reject) =>
    canvas.toBlob(
      (blob) => (blob ? resolve(blob) : reject(new Error("unreadable picture"))),
      "image/jpeg",
      0.85,
    ),
  );
}
