/** The lines of text on a picture of a cover, read on this device. */
export function readCover(picture: Blob): Promise<string[]> {
  // A worker for each picture: ending it gives back the memory the models take.
  const worker = new Worker(new URL("./worker.ts", import.meta.url), { type: "module" });
  return new Promise<string[]>((resolve, reject) => {
    worker.onmessage = (event: MessageEvent<{ lines?: string[]; error?: string }>) => {
      if (event.data.lines) resolve(event.data.lines);
      else reject(new Error(event.data.error));
    };
    worker.onerror = () => reject(new Error("the reader did not start"));
    worker.postMessage(picture);
  }).finally(() => worker.terminate());
}
