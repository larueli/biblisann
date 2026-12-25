import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { HomePage } from "./HomePage";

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

const data = vi.hoisted(() => ({ value: {} as Record<string, unknown> }));

vi.mock("../../api/client", () => ({
  problemMessage: () => "request failed",
  api: {
    GET: vi.fn(async (url: string, init?: { params: { query?: { q?: string } } }) => {
      if (url === "/v1/libraries") return { data: [{ id: "l1", name: "Home", role: "admin" }] };
      if (url === "/v1/libraries/{id}/instances") {
        const q = init?.params.query?.q;
        const book = (id: string, work: string, title: string) => ({
          id,
          work_id: work,
          title,
          authors: ["A. Writer"],
        });
        return {
          data: {
            items: q
              ? [book("copy-other", "w-other", q), book("copy-1", "w1", q)]
              : [book("copy-2", "w2", "Newest Arrival")],
          },
        };
      }
      return { data: data.value[url] };
    }),
  },
}));

const loan = (title: string, due: string) => ({
  id: title,
  title,
  due_on: due,
  direction: "lent",
  counterparty: "A friend",
});

beforeEach(() => {
  data.value = {
    "/v1/loans": [loan("Overdue Book", "2000-01-01"), loan("Fine Book", "2999-01-01")],
    "/v1/me/reading": [{ work_id: "w1", title: "Open Book", authors: ["A. Writer"] }],
    "/v1/me/stats": {
      by_status: { to_read: 4, reading: 1, read: 9 },
      read_per_year: { [new Date().getFullYear()]: 3 },
      average_grade: 7.25,
      graded: 4,
    },
  };
});
afterEach(cleanup);

function show() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <HomePage />
    </QueryClientProvider>,
  );
}

describe("HomePage", () => {
  it("lists only the loans that are late", async () => {
    show();
    const late = await screen.findByRole("region", { name: "Overdue loans" });
    expect(within(late).getByText("Overdue Book")).toBeInTheDocument();
    expect(within(late).queryByText("Fine Book")).toBeNull();
  });

  it("links the book being read to the copy of the same work", async () => {
    show();
    const reading = await screen.findByRole("region", { name: "Reading now" });
    const link = await within(reading).findByRole("link", { name: /Open Book/ });
    expect(link.getAttribute("href")).toBe("/book/copy-1");
  });

  it("shows recent arrivals and the reading figures", async () => {
    show();
    expect(await screen.findByRole("link", { name: /Newest Arrival/ })).toBeInTheDocument();
    const figures = await screen.findByRole("region", { name: "My reading" });
    expect(within(figures).getByText("Read this year").nextSibling?.textContent).toBe("3");
    expect(within(figures).getByText("To read").nextSibling?.textContent).toBe("4");
    expect(within(figures).getByText("Average grade").nextSibling?.textContent).toBe("7.3");
  });
});
