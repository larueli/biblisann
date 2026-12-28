# 0037. Reading covers on the device

Date: 2026-12-27
Status: Accepted

## Context

A book without a usable ISBN is typed in by hand. The owner wants the cover read to save typing, with nothing needed beyond the local network: no outside service when the app runs. The text only fills the form; nothing is searched with it.

## Decision

- The browser runs PaddleOCR's PP-OCRv6 tiny detection and recognition models with ONNX Runtime Web, in a worker that ends after each picture. The picture never leaves the device.
- The app says nothing about which line is the title: it lists what it read, and the person puts each line where it belongs.
- The models are downloaded when the app is built, checked against fixed SHA-256 sums (`web/scripts/fetch-ocr-models.mjs`), and embedded in the binary. The browser fetches them from the server on first use; the runtime is left out of the service worker's precache.

## Alternatives

- **The `@paddleocr/paddleocr-js` package.** It depends on OpenCV.js, which builds functions from strings and needs `unsafe-eval` in the content security policy. Running the two models directly needs about 150 lines of our own and no OpenCV.
- **A PaddleOCR service beside Biblisann.** A second runtime for operators to run.
- **A vision language model.** Already offered for shelf photos; it needs a model server.
- **The phone's own text recognition** (copy and paste). Works without any code, but is clumsy.

## Consequences

- The binary grows by about 21 MB; the first use on a device downloads as much.
- Building needs network access to PaddleOCR's model host, as it does to the package registries. If the host drops the files, builds fail until the address is changed.
- The pipeline handles upright or slightly tilted text. Small or decorative lettering is misread; the person corrects it.
- Reading quality was tried on two publisher images only, not on phone photos.
