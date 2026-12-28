import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { chooseLibrary } from "../library/currentLibrary";
import { findPlaceLibrary } from "./PlaceRedirect";
import { ShelvesPage } from "./ShelvesPage";

// The address bar, as far as this screen uses it: which place is shown.
const address = vi.hoisted(() => ({
  search: {} as { place?: string },
  listeners: new Set<() => void>(),
  go(search: { place?: string }) {
    this.search = search;
    for (const listener of this.listeners) listener();
  },
}));

vi.mock("@tanstack/react-router", async () => {
  const { useSyncExternalStore } = await import("react");
  return {
    Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
    Navigate: () => null,
    useParams: () => ({}),
    useSearch: () =>
      useSyncExternalStore(
        (listener) => {
          address.listeners.add(listener);
          return () => address.listeners.delete(listener);
        },
        () => address.search,
      ),
    useNavigate: () => (to: { search: { place?: string } }) => address.go(to.search),
  };
});

const calls = vi.hoisted(() => ({ put: vi.fn(), del: vi.fn(), post: vi.fn() }));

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
      POST: calls.post.mockResolvedValue({ data: { id: "new" }, response: { ok: true } }),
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

beforeEach(() => {
  chooseLibrary("l2");
  address.search = {};
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("ShelvesPage", () => {
  const open = async (...names: string[]) => {
    for (const name of names) fireEvent.click(await screen.findByRole("button", { name }));
  };
  const path = () =>
    within(screen.getByRole("navigation", { name: "You are here" }))
      .getAllByRole("listitem")
      .map((i) => i.textContent?.replace("›", ""));

  it("starts with the top-level places of the chosen library", async () => {
    show();
    expect(await screen.findByRole("button", { name: "Study" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Oak case" })).toBeNull();
    expect(screen.queryByRole("button", { name: "First shelf" })).toBeNull();
  });

  it("goes down level by level and back up by the path", async () => {
    show();
    await open("Study", "Oak case", "Shelf 2");
    expect(path()).toEqual(["All places", "Study", "Oak case", "Shelf 2"]);
    await open("Study");
    expect(path()).toEqual(["All places", "Study"]);
    await open("All places");
    expect(screen.queryByRole("region", { name: "Oak case" })).toBeNull();
  });

  it("draws a bookcase in a room with its shelves as rows", async () => {
    show();
    await open("Study");
    const bookcase = await screen.findByRole("region", { name: "Oak case" });
    expect(
      within(bookcase)
        .getAllByRole("region")
        .map((r) => r.getAttribute("aria-label")),
    ).toEqual(["Shelf 2", "Shelf 10", "Oak case (directly here)"]);
  });

  it("offers one labels button however often the place is changed", async () => {
    show();
    await open("Study", "Oak case", "Shelf 2", "Oak case", "Study");
    expect(screen.getAllByRole("button", { name: /^Labels of/ })).toHaveLength(1);
  });

  it("says what the labels control is for, and names a single shelf only once", async () => {
    show();
    await open("Study", "Oak case", "Shelf 2");
    expect(screen.getByText("Labels")).toBeInTheDocument();
    const board = screen.getByRole("region", { name: "Shelf 2" });
    expect(within(board).getByRole("heading", { name: "Shelf 2" })).toHaveClass("sr-only");
  });

  it("remembers whether to draw spine photos", async () => {
    show();
    const toggle = await screen.findByRole("button", { name: "Spine photos" });
    expect(toggle).toHaveAttribute("aria-pressed", "true");
    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-pressed", "false");
    cleanup();
    show();
    expect(await screen.findByRole("button", { name: "Spine photos" })).toHaveAttribute(
      "aria-pressed",
      "false",
    );
    localStorage.clear();
  });

  it("adds a place inside the one on screen", async () => {
    show();
    await open("Study", "New place");
    fireEvent.change(screen.getByRole("textbox", { name: "Name of a place inside" }), {
      target: { value: "Desk" },
    });
    await open("Add place");
    await waitFor(() =>
      expect(calls.post).toHaveBeenCalledWith("/v1/libraries/{id}/places", {
        params: { path: { id: "l2" } },
        body: { name: "Desk", parent_id: "room" },
      }),
    );
  });

  it("indents the places in menus by their level", async () => {
    show();
    await open("Study", "Edit place");
    const parents = within(screen.getByRole("combobox", { name: "Inside" })).getAllByRole("option");
    // The room cannot go inside itself or what it holds.
    expect(parents.map((o) => o.textContent)).toEqual(["Top level"]);
    await open("Oak case", "Edit place");
    expect(
      within(screen.getByRole("combobox", { name: "Inside" }))
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Top level", "Study"]);
  });

  it("deletes a place only once confirmed", async () => {
    show();
    await open("Study", "Edit place", "Delete place");
    expect(calls.del).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Yes, delete" }));
    await waitFor(() => expect(calls.del).toHaveBeenCalledTimes(1));
  });

  it("renames a place without moving it", async () => {
    show();
    await open("Study", "Oak case", "Edit place");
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
