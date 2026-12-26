import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { api } from "../../api/client";
import { DiscoverPage } from "./DiscoverPage";

vi.mock("../../api/client", () => ({
  problemMessage: () => "failed",
  api: {
    GET: vi.fn(async (path: string) => ({
      data:
        path === "/v1/lists"
          ? [{ id: "wl", kind: "wishlist", name: "Wishlist" }]
          : {
              model_host: "models.example.org",
              model_allowed: false,
              warnings: [],
              read: [],
              get: [{ source: "series", title: "Tides", volume: 2, authors: [] }],
              updated_at: "2026-01-01T00:00:00Z",
            },
    })),
    POST: vi.fn(async () => ({ data: {} })),
    PUT: vi.fn(async () => ({ data: {} })),
  },
}));
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));

afterEach(cleanup);

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <DiscoverPage />
    </QueryClientProvider>,
  );

describe("DiscoverPage", () => {
  it("adds a missing volume to the wishlist under its series", async () => {
    show();
    fireEvent.click(await screen.findByRole("button", { name: "Add to wishlist" }));
    await screen.findByText("On your wishlist");
    expect(api.POST).toHaveBeenCalledWith("/v1/lists/{id}/items", {
      params: { path: { id: "wl" } },
      body: { title: "Tides, vol. 2", authors: [], series_name: "Tides", series_position: 2 },
    });
  });

  it("says what leaves the server, and where to, before asking the model", async () => {
    show();
    expect(await screen.findByText(/models\.example\.org/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Allow" }));
    await waitFor(() =>
      expect(api.PUT).toHaveBeenCalledWith("/v1/discover/consent", {
        body: { model: true, host: "models.example.org" },
      }),
    );
  });
});
