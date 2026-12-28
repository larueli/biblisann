import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { Attachments } from "./Attachments";

const calls = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(async () => ({ data: {} })),
  del: vi.fn(async () => ({ response: { ok: true } })),
  shrink: vi.fn(async () => new Blob(["smaller"])),
}));
vi.mock("../../api/client", () => ({
  problemMessage: () => "request failed",
  api: { GET: calls.get, POST: calls.post, DELETE: calls.del },
}));
vi.mock("../photo/shrink", () => ({ shrink: calls.shrink }));

URL.createObjectURL = () => "blob:preview";
URL.revokeObjectURL = () => {};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const file = (over: object) => ({
  id: "f1",
  role: "file",
  name: "receipt.pdf",
  picture: false,
  size: 2048,
  created_at: "",
  ...over,
});

function show(kind: "copy" | "place", canEdit: boolean, items: object[] = [], max = 1000) {
  calls.get.mockResolvedValue({ data: { items, max_bytes: max } });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Attachments kind={kind} id="x" canEdit={canEdit} />
    </QueryClientProvider>,
  );
}

const choose = (label: string, chosen: File) =>
  fireEvent.change(screen.getByLabelText(label), { target: { files: [chosen] } });

describe("Attachments", () => {
  it("offers files as downloads and shows the pictures of the covers", async () => {
    show("copy", false, [file({}), file({ id: "f2", role: "back", name: "b.jpg", picture: true })]);
    const link = await screen.findByRole("link", { name: "receipt.pdf" });
    expect(link).toHaveAttribute("href", "/v1/files/f1/content");
    expect(link).toHaveAttribute("download", "receipt.pdf");
    expect(screen.getByRole("img", { name: "Back cover" })).toHaveAttribute(
      "src",
      "/v1/files/f2/content",
    );
    expect(screen.queryByLabelText("Add a file")).not.toBeInTheDocument();
  });

  it("sends a file as it is, and a cover made smaller first", async () => {
    show("copy", true);
    await screen.findByLabelText("Add a file");
    const doc = new File(["text"], "note.txt", { type: "text/plain" });
    choose("Add a file", doc);
    await waitFor(() =>
      expect(calls.post).toHaveBeenCalledWith(
        "/v1/instances/{id}/files",
        expect.objectContaining({
          params: { path: { id: "x" }, query: { name: "note.txt", role: "file" } },
          body: doc,
        }),
      ),
    );
    expect(calls.shrink).not.toHaveBeenCalled();
  });

  it("lets a cover photo be turned and cropped before it is sent", async () => {
    show("copy", true);
    await screen.findByLabelText("Add a file");
    const chosen = new File(["heic"], "s.heic", { type: "image/heic" });
    choose("Photo of the spine", chosen);
    const corner = await screen.findByRole("button", { name: "Top left corner" });
    expect(calls.post).not.toHaveBeenCalled();
    fireEvent.keyDown(corner, { key: "ArrowRight" });
    let turned = () => {};
    calls.shrink.mockImplementationOnce(
      () => new Promise((resolve) => (turned = () => resolve(new Blob(["turned"])))),
    );
    fireEvent.click(screen.getByRole("button", { name: "Turn" }));
    await waitFor(() => expect(calls.shrink).toHaveBeenLastCalledWith(chosen, { turns: 1 }));
    // Not the picture as it was, while the turned one is being made.
    expect(screen.getByRole("button", { name: "Use this photo" })).toBeDisabled();
    turned();
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Use this photo" })).toBeEnabled(),
    );
    fireEvent.click(screen.getByRole("button", { name: "Use this photo" }));
    await waitFor(() => expect(calls.post).toHaveBeenCalledTimes(1));
    expect(calls.shrink).toHaveBeenLastCalledWith(expect.any(Blob), {
      crop: { x: 0, y: 0, w: 1, h: 1 },
      edge: 1024,
    });
  });

  it("sends a cover photo the browser cannot read as it is", async () => {
    calls.shrink.mockRejectedValueOnce(new Error("unreadable"));
    show("copy", true);
    await screen.findByLabelText("Add a file");
    const chosen = new File(["raw"], "s.heic", { type: "image/heic" });
    choose("Photo of the spine", chosen);
    await waitFor(() =>
      expect(calls.post).toHaveBeenCalledWith(
        "/v1/instances/{id}/files",
        expect.objectContaining({ body: chosen }),
      ),
    );
  });

  it("refuses a file over the server's limit without sending it", async () => {
    show("place", true, [], 3);
    await screen.findByLabelText("Add a file");
    choose("Add a file", new File(["too long"], "a.txt"));
    expect(await screen.findByRole("alert")).toHaveTextContent("too large");
    expect(calls.post).not.toHaveBeenCalled();
    expect(screen.queryByLabelText("Photo of the spine")).not.toBeInTheDocument();
  });

  it("removes a file once confirmed", async () => {
    show("place", true, [file({})]);
    const item = (await screen.findByRole("link", { name: "receipt.pdf" })).closest("li");
    fireEvent.click(within(item as HTMLElement).getByRole("button", { name: /Remove/ }));
    expect(calls.del).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Yes, remove it" }));
    await waitFor(() =>
      expect(calls.del).toHaveBeenCalledWith("/v1/files/{id}", { params: { path: { id: "f1" } } }),
    );
  });
});
