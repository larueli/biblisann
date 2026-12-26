import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { chooseLibrary } from "./currentLibrary";
import { LibraryPage } from "./LibraryPage";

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
    return { data: { items: [] } };
  }),
);
vi.mock("../../api/client", () => ({ problemMessage: () => "", api: { GET: get } }));
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("LibraryPage", () => {
  it("narrows the library to one of its labels", async () => {
    chooseLibrary("home");
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LibraryPage />
      </QueryClientProvider>,
    );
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
});
