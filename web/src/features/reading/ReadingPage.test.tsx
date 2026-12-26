import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { ReadingPage } from "./ReadingPage";

vi.mock("@tanstack/react-router", () => ({
  Link: ({
    children,
    to,
    params,
  }: {
    children: React.ReactNode;
    to: string;
    params?: Record<string, string>;
  }) => <a href={to.replace(/\$(\w+)/, (_, k) => params?.[k] ?? "")}>{children}</a>,
}));

type Query = { status?: string; cursor?: string };
const data = vi.hoisted(() => ({ get: (_url: string, _query: Query): unknown => undefined }));

vi.mock("../../api/client", () => ({
  problemMessage: () => "request failed",
  api: {
    GET: vi.fn(async (url: string, init?: { params: { query?: Query } }) => ({
      data: data.get(url, init?.params.query ?? {}),
    })),
  },
}));

const entry = (title: string, status: string, finished_on?: string, instance_id?: string) => ({
  id: `${title}-${finished_on}`,
  work_id: title,
  title,
  authors: ["A. Writer"],
  status,
  finished_on,
  instance_id,
});

function respond(finished: unknown[], older: unknown[] = [], dropped: unknown[] = []) {
  data.get = (url, query) => {
    if (url === "/v1/me/stats")
      return {
        by_status: { to_read: 1, read: 2 },
        read_per_year: { "2025": 2, "2024": 7 },
        works_read: 8,
        average_grade: 0,
        graded: 0,
      };
    if (url === "/v1/me/reading")
      return query.status === "to_read"
        ? [{ work_id: "w9", title: "Waiting Book", authors: [], status: "to_read" }]
        : [
            {
              work_id: "w1",
              title: "Open Book",
              authors: [],
              status: "reading",
              instance_id: "c1",
            },
          ];
    if (query.status === "abandoned") return { items: dropped };
    if (query.cursor) return { items: older };
    return { items: finished, ...(older.length ? { next_cursor: "next" } : {}) };
  };
}

beforeEach(() =>
  respond([
    entry("Late Book", "read", "2025-06-02", "c2"),
    entry("Early Book", "read", "2024-01-15"),
    entry("Undated Book", "read"),
  ]),
);
afterEach(cleanup);

function show() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ReadingPage />
    </QueryClientProvider>,
  );
}

const region = (name: string | RegExp) => screen.findByRole("region", { name });

describe("ReadingPage", () => {
  it("groups finished books under their year with that year's count", async () => {
    show();
    const y2025 = await region("2025");
    expect(within(y2025).getByRole("link", { name: /Late Book/ })).toHaveAttribute(
      "href",
      "/book/c2",
    );
    expect(within(y2025).getByText("2 finished")).toBeInTheDocument();
    // A book with no copy any more is shown without a link.
    const y2024 = await region("2024");
    expect(within(y2024).getByText("Early Book")).toBeInTheDocument();
    expect(within(y2024).queryByRole("link")).toBeNull();
    expect(within(await region("Date unknown")).getByText("Undated Book")).toBeInTheDocument();
  });

  it("shows what is in progress, what waits and the totals", async () => {
    show();
    const now = await region("In progress");
    expect(await within(now).findByRole("link", { name: /Open Book/ })).toBeInTheDocument();
    expect(
      await within(await region("Want to read")).findByText("Waiting Book"),
    ).toBeInTheDocument();
    expect(await screen.findByText("8 books read in all.")).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Abandoned" })).toBeNull();
  });

  it("says an abandoned book was stopped, not finished", async () => {
    respond([], [], [entry("Heavy Book", "abandoned", "2025-01-09")]);
    show();
    const dropped = await region("Abandoned");
    expect(within(dropped).getByText("Stopped Jan 9, 2025")).toBeInTheDocument();
  });

  it("loads older readings on demand", async () => {
    respond([entry("Late Book", "read", "2025-06-02")], [entry("Old Book", "read", "2024-03-01")]);
    show();
    fireEvent.click(await screen.findByRole("button", { name: "Show older readings" }));
    expect(await screen.findByText("Old Book")).toBeInTheDocument();
  });

  it("invites to start when there is nothing yet", async () => {
    data.get = (url) => {
      if (url === "/v1/me/stats") return { by_status: {}, read_per_year: {}, works_read: 0 };
      return url === "/v1/me/reading" ? [] : { items: [] };
    };
    show();
    expect(await screen.findByRole("link", { name: "Browse the library" })).toBeInTheDocument();
  });
});
