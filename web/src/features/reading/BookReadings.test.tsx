import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { BookReadings } from "./BookReadings";

const api = vi.hoisted(() => ({
  GET: vi.fn(async () => ({
    data: {
      items: [
        { id: "r2", work_id: "w1", status: "reading", started_on: "2026-02-01" },
        { id: "r1", work_id: "w1", status: "read", finished_on: "2024-05-03" },
      ],
    },
  })),
  POST: vi.fn(async () => ({})),
  PUT: vi.fn(async (): Promise<{ error?: unknown }> => ({})),
  DELETE: vi.fn(async () => ({})),
}));
vi.mock("../../api/client", () => ({ problemMessage: () => "invalid", api }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

async function show() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <BookReadings workId="w1" />
    </QueryClientProvider>,
  );
  return screen.findAllByRole("listitem");
}

const press = (name: string, scope: HTMLElement = document.body) =>
  fireEvent.click(within(scope).getByRole("button", { name }));
const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

describe("BookReadings", () => {
  it("records a past reading", async () => {
    await show();
    press("Add a past reading");
    type("Finished on", "2020-08-09");
    press("Save");
    await waitFor(() =>
      expect(api.POST).toHaveBeenCalledWith("/v1/works/{id}/readings", {
        params: { path: { id: "w1" } },
        body: { status: "read", finished_on: "2020-08-09" },
      }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("changes the dates of an entry", async () => {
    const [, old] = await show();
    press("Edit", old);
    type("Started on", "2024-04-01");
    press("Save");
    await waitFor(() =>
      expect(api.PUT).toHaveBeenCalledWith("/v1/me/readings/{id}", {
        params: { path: { id: "r1" } },
        body: { started_on: "2024-04-01", finished_on: "2024-05-03" },
      }),
    );
  });

  it("offers no end date for a reading in progress", async () => {
    const [open] = await show();
    press("Edit", open);
    expect(screen.queryByLabelText("Finished on")).toBeNull();
  });

  it("asks before deleting", async () => {
    const [, old] = await show();
    press("Edit", old);
    press("Delete");
    expect(api.DELETE).not.toHaveBeenCalled();
    press("Delete this reading");
    await waitFor(() =>
      expect(api.DELETE).toHaveBeenCalledWith("/v1/me/readings/{id}", {
        params: { path: { id: "r1" } },
      }),
    );
  });

  it("says what to check when the dates are refused", async () => {
    api.PUT.mockResolvedValueOnce({ error: { status: 422 } });
    const [, old] = await show();
    press("Edit", old);
    press("Save");
    expect(await screen.findByRole("alert")).toHaveTextContent("invalid");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });
});
