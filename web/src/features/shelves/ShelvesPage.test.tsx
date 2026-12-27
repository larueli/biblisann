import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { chooseLibrary } from "../library/currentLibrary";
import { findPlaceLibrary } from "./PlaceRedirect";
import { ShelvesPage } from "./ShelvesPage";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
  Navigate: () => null,
  useParams: () => ({}),
}));

const calls = vi.hoisted(() => ({ put: vi.fn(), del: vi.fn() }));

vi.mock("../../api/client", () => {
  const places: Record<string, unknown[]> = {
    l1: [{ id: "p1", name: "First shelf", kind: "place", position: 0 }],
    l2: [
      { id: "room", name: "Study", kind: "room", position: 0 },
      { id: "case", name: "Oak case", kind: "shelf", position: 3, parent_id: "room" },
      { id: "s10", name: "Shelf 10", kind: "place", position: 0, parent_id: "case" },
      { id: "s2", name: "Shelf 2", kind: "place", position: 0, parent_id: "case" },
    ],
  };
  return {
    problemMessage: () => "request failed",
    api: {
      GET: vi.fn(async (url: string, init?: { params: { path: { id: string } } }) => {
        if (url === "/v1/libraries")
          return {
            data: [
              { id: "l1", name: "One", role: "admin" },
              { id: "l2", name: "Two", role: "admin" },
            ],
          };
        if (url === "/v1/libraries/{id}/places")
          return { data: places[init?.params.path.id ?? ""] };
        if (url === "/v1/labels" || url.endsWith("/labels")) return { data: [] };
        return { data: { items: [] } };
      }),
      PUT: calls.put.mockResolvedValue({ response: { ok: true } }),
      DELETE: calls.del.mockResolvedValue({ response: { ok: true } }),
      POST: vi.fn(async () => ({ response: { ok: true } })),
    },
  };
});

function show() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ShelvesPage />
    </QueryClientProvider>,
  );
}

beforeEach(() => chooseLibrary("l2"));
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("ShelvesPage", () => {
  it("shows the places of the chosen library", async () => {
    show();
    expect(await screen.findByRole("option", { name: "Study › Oak case" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "First shelf" })).toBeNull();
  });

  it("draws a bookcase in a room with its shelves as rows", async () => {
    show();
    const bookcase = await screen.findByRole("region", { name: "Oak case" });
    expect(
      within(bookcase)
        .getAllByRole("region")
        .map((r) => r.getAttribute("aria-label")),
    ).toEqual(["Shelf 2", "Shelf 10", "Oak case (directly here)"]);
  });

  it("offers one labels button however often the place is changed", async () => {
    show();
    const choose = await screen.findByRole("combobox", { name: "Shelf or room" });
    for (const id of ["case", "s2", "s10", "room"])
      fireEvent.change(choose, { target: { value: id } });
    expect(screen.getAllByRole("button", { name: /^Labels of/ })).toHaveLength(1);
  });

  it("deletes a place only once confirmed", async () => {
    show();
    fireEvent.click(await screen.findByRole("button", { name: "Edit place" }));
    fireEvent.click(screen.getByRole("button", { name: "Delete place" }));
    expect(calls.del).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Yes, delete" }));
    await waitFor(() => expect(calls.del).toHaveBeenCalledTimes(1));
  });

  it("renames a place without moving it", async () => {
    show();
    const select = await screen.findByLabelText("Shelf or room");
    await screen.findByRole("option", { name: "Study › Oak case" });
    fireEvent.change(select, { target: { value: "case" } });
    fireEvent.click(screen.getByRole("button", { name: "Edit place" }));
    fireEvent.change(screen.getByDisplayValue("Oak case"), { target: { value: "Pine case" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(calls.put).toHaveBeenCalledWith("/v1/places/{id}", {
        params: { path: { id: "case" } },
        body: { name: "Pine case", kind: "shelf", position: 3, parent_id: "room" },
      }),
    );
  });
});

describe("findPlaceLibrary", () => {
  it("finds the library a place label belongs to", async () => {
    expect(await findPlaceLibrary(["l1", "l2"], "case")).toBe("l2");
    expect(await findPlaceLibrary(["l1", "l2"], "unknown")).toBeNull();
  });
});
