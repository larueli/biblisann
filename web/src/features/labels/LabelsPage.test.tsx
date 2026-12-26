import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { LabelsPage } from "./LabelsPage";

const api = vi.hoisted(() => ({
  GET: vi.fn(async () => ({
    data: [
      { id: "signed", name: "Signed", color: "red", library_id: "home" },
      { id: "loved", name: "Loved", color: "teal" },
    ],
  })),
  POST: vi.fn(async () => ({ data: {} })),
  PATCH: vi.fn(async (): Promise<{ error?: unknown }> => ({})),
  DELETE: vi.fn(async (): Promise<{ error?: unknown }> => ({})),
}));
vi.mock("../../api/client", () => ({ problemMessage: () => "name taken", api }));
vi.mock("../library/useLibraries", () => ({
  useLibraries: () => ({ data: [{ id: "home", name: "Home", role: "read" }] }),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LabelsPage />
    </QueryClientProvider>,
  );
const row = async (name: string) =>
  (await screen.findByText(name, { selector: "span" })).closest("li") as HTMLElement;

describe("LabelsPage", () => {
  it("renames and recolours your own label", async () => {
    show();
    const loved = await row("Loved");
    fireEvent.click(within(loved).getByRole("button", { name: "Edit Loved" }));
    fireEvent.change(within(loved).getByLabelText("Name"), { target: { value: "Favourite" } });
    fireEvent.change(within(loved).getByLabelText("Colour"), { target: { value: "amber" } });
    fireEvent.click(within(loved).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(api.PATCH).toHaveBeenCalledWith("/v1/labels/{id}", {
        params: { path: { id: "loved" } },
        body: { name: "Favourite", color: "amber" },
      }),
    );
  });

  it("deletes a label only once confirmed", async () => {
    show();
    fireEvent.click(within(await row("Loved")).getByRole("button", { name: "Delete Loved" }));
    expect(api.DELETE).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Yes, delete" }));
    await waitFor(() =>
      expect(api.DELETE).toHaveBeenCalledWith("/v1/labels/{id}", {
        params: { path: { id: "loved" } },
      }),
    );
  });

  it("offers no change to a shared label of a library you only read", async () => {
    show();
    const signed = await row("Signed");
    expect(within(signed).getByText("Home")).toBeInTheDocument();
    expect(within(signed).queryByRole("button")).toBeNull();
  });
});
