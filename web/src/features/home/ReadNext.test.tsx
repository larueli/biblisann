import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { ReadNext } from "./ReadNext";

vi.mock("../../api/client", () => ({
  api: {
    GET: vi.fn(async () => ({
      data: [
        {
          work_id: "w",
          instance_id: "i",
          library_id: "l",
          title: "Tide two",
          authors: ["Ada Ames"],
          reasons: [{ kind: "next_in_series", name: "Tides" }, { kind: "to_read" }],
        },
      ],
    })),
  },
}));
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));

afterEach(cleanup);

describe("ReadNext", () => {
  it("says why each book is suggested", async () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ReadNext />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("Tide two")).toBeInTheDocument();
    expect(screen.getByText("Next in Tides · You marked it to read")).toBeInTheDocument();
  });
});
