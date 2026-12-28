import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { StatsPage } from "./StatsPage";

const stats = {
  copies: 4,
  unpriced: 1,
  values: [{ price: { amount: "10.50", currency: "EUR" }, copies: 2 }],
  authors: [{ id: "a", name: "Ada Invented", copies: 4 }],
  series: [],
  publishers: [{ name: "Glass Press", copies: 2 }],
  formats: [{ name: "pocket", copies: 3 }],
  labels: [],
};
const get = vi.hoisted(() => vi.fn());
vi.mock("../../api/client", () => ({ api: { GET: get } }));
vi.mock("../library/currentLibrary", () => ({ useCurrentLibrary: () => "home" }));
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));

afterEach(cleanup);

describe("StatsPage", () => {
  it("shows the value per currency and the rankings that have something", async () => {
    get.mockResolvedValue({ data: stats });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <StatsPage />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("€10.50")).toBeInTheDocument();
    expect(screen.getByText("1 book without a price")).toBeInTheDocument();
    const authors = screen.getByRole("region", { name: "Authors" });
    expect(within(authors).getByRole("link", { name: "Ada Invented" })).toBeInTheDocument();
    const formats = screen.getByRole("region", { name: "Formats" });
    expect(within(formats).getByRole("listitem")).toHaveTextContent("Pocket3");
    expect(screen.queryByRole("region", { name: "Series" })).not.toBeInTheDocument();
  });
});
