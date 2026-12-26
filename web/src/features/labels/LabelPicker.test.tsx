import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { LabelPicker } from "./LabelPicker";

const api = vi.hoisted(() => ({
  GET: vi.fn(),
  POST: vi.fn(),
  PUT: vi.fn(async (): Promise<{ error?: unknown }> => ({})),
  DELETE: vi.fn(async (): Promise<{ error?: unknown }> => ({})),
}));
vi.mock("../../api/client", () => ({ problemMessage: () => "not allowed", api }));

const library = vi.hoisted(() => ({ role: "edit" }));
vi.mock("../library/useLibraries", () => ({
  useLibraries: () => ({ data: [{ id: "home", name: "Home", role: library.role }] }),
}));

const signed = { id: "signed", name: "Signed", color: "red", library_id: "home" };
const loved = { id: "loved", name: "Loved", color: "teal" };
const elsewhere = { id: "else", name: "Elsewhere", color: "blue", library_id: "other" };

api.GET.mockImplementation(async (path: string) =>
  path === "/v1/labels" ? { data: [signed, loved, elsewhere] } : { data: [signed] },
);
api.POST.mockImplementation(async () => ({ data: { id: "new", name: "Gift", color: "gray" } }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  library.role = "edit";
});

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LabelPicker kind="works" targetId="w1" libraryId="home" name="Harbour" />
    </QueryClientProvider>,
  );
const open = async () => {
  fireEvent.click(await screen.findByRole("button", { name: "Labels of Harbour" }));
  await screen.findByRole("checkbox", { name: "Loved" });
};
const at = (id: string) => ({ params: { path: { id, kind: "works", target_id: "w1" } } });

describe("LabelPicker", () => {
  it("shows what is on the book, and offers this library's labels and your own", async () => {
    show();
    expect(await screen.findByText("Signed")).toBeInTheDocument();
    await open();
    expect(screen.getByRole("checkbox", { name: "Signed" })).toBeChecked();
    expect(screen.queryByRole("checkbox", { name: "Elsewhere" })).toBeNull();
  });

  it("puts a label on and takes one off", async () => {
    show();
    await open();
    fireEvent.click(screen.getByRole("checkbox", { name: "Loved" }));
    await waitFor(() =>
      expect(api.PUT).toHaveBeenCalledWith(
        "/v1/labels/{id}/targets/{kind}/{target_id}",
        at("loved"),
      ),
    );
    fireEvent.click(screen.getByRole("checkbox", { name: "Signed" }));
    await waitFor(() =>
      expect(api.DELETE).toHaveBeenCalledWith(
        "/v1/labels/{id}/targets/{kind}/{target_id}",
        at("signed"),
      ),
    );
  });

  it("creates a label and puts it on at once", async () => {
    show();
    await open();
    fireEvent.change(screen.getByLabelText("New label"), { target: { value: "Gift" } });
    fireEvent.click(screen.getByRole("button", { name: "Create" }));
    await waitFor(() =>
      expect(api.POST).toHaveBeenCalledWith("/v1/labels", {
        body: { name: "Gift", color: "gray" },
      }),
    );
    await waitFor(() =>
      expect(api.PUT).toHaveBeenCalledWith("/v1/labels/{id}/targets/{kind}/{target_id}", at("new")),
    );
  });

  it("leaves a reader only their own labels to change", async () => {
    library.role = "read";
    show();
    await open();
    expect(screen.getByRole("checkbox", { name: "Signed" })).toBeDisabled();
    expect(screen.getByRole("checkbox", { name: "Loved" })).toBeEnabled();
    expect(screen.queryByRole("checkbox", { name: "Share with the library" })).toBeNull();
  });
});
