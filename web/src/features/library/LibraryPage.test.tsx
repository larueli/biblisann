import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { chooseLibrary } from "./currentLibrary";
import { LibraryPage } from "./LibraryPage";

const search = vi.hoisted(() => ({ value: {} as { author?: string; by?: string } }));
const get = vi.hoisted(() =>
  vi.fn(async (path: string, _init?: unknown) => {
    if (path === "/v1/libraries") return { data: [{ id: "home", name: "Home", role: "read" }] };
    if (path === "/v1/labels")
      return {
        data: [
          { id: "signed", name: "Signed", color: "red", library_id: "home" },
          { id: "else", name: "Elsewhere", color: "blue", library_id: "other" },
        ],
      };
    if (path === "/v1/libraries/{id}/places")
      return { data: [{ id: "attic", name: "Attic", kind: "shelf" }] };
    return { data: { items: [] } };
  }),
);
vi.mock("../../api/client", () => ({ problemMessage: () => "", api: { GET: get } }));
vi.mock("@tanstack/react-router", () => ({
  useSearch: () => search.value,
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));

afterEach(() => {
  search.value = {};
  cleanup();
  vi.clearAllMocks();
});

function show() {
  chooseLibrary("home");
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LibraryPage />
    </QueryClientProvider>,
  );
}

describe("LibraryPage", () => {
  it("narrows the library to one of its labels", async () => {
    show();
    await screen.findByRole("option", { name: "Signed" });
    expect(screen.queryByRole("option", { name: "Elsewhere" })).toBeNull();
    fireEvent.change(screen.getByLabelText("Filter by label"), { target: { value: "signed" } });
    await waitFor(() =>
      expect(get).toHaveBeenCalledWith("/v1/libraries/{id}/instances", {
        params: { path: { id: "home" }, query: { label_id: "signed", limit: 100 } },
      }),
    );
    expect(await screen.findByText("No book carries this label.")).toBeInTheDocument();
    expect(screen.queryByText("Add your first book")).toBeNull();
  });

  it("combines status, place and order", async () => {
    show();
    await screen.findByRole("option", { name: "Attic" });
    fireEvent.change(screen.getByLabelText("Filter by reading status"), {
      target: { value: "none" },
    });
    fireEvent.change(screen.getByLabelText("Filter by place"), { target: { value: "attic" } });
    fireEvent.change(screen.getByLabelText("Sort by"), { target: { value: "title" } });
    await waitFor(() =>
      expect(get).toHaveBeenCalledWith("/v1/libraries/{id}/instances", {
        params: {
          path: { id: "home" },
          query: { status: "none", place_id: "attic", sort: "title", limit: 100 },
        },
      }),
    );
    expect(await screen.findByText("No book matches.")).toBeInTheDocument();
  });

  it("narrows to the books still to check", async () => {
    show();
    fireEvent.click(await screen.findByRole("checkbox", { name: "Only books to check" }));
    await waitFor(() =>
      expect(get).toHaveBeenCalledWith("/v1/libraries/{id}/instances", {
        params: { path: { id: "home" }, query: { to_check: true, limit: 100 } },
      }),
    );
    expect(await screen.findByText("No book matches.")).toBeInTheDocument();
  });

  it("shows one author's books when asked from a book", async () => {
    search.value = { author: "ada", by: "Ada Ames" };
    show();
    expect(await screen.findByText("Books by Ada Ames")).toBeInTheDocument();
    await waitFor(() =>
      expect(get).toHaveBeenCalledWith("/v1/libraries/{id}/instances", {
        params: { path: { id: "home" }, query: { author_id: "ada", limit: 100 } },
      }),
    );
  });
});
