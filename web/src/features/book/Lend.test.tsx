import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { Lend } from "./BookPage";

const post = vi.hoisted(() => vi.fn(async () => ({})));
vi.mock("../../api/client", () => ({ problemMessage: () => "", api: { POST: post } }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function lend(due?: string) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Lend instanceId="copy" />
    </QueryClientProvider>,
  );
  fireEvent.change(screen.getByLabelText("Lend to…"), { target: { value: "A friend" } });
  if (due) fireEvent.change(screen.getByLabelText("Due date"), { target: { value: due } });
  fireEvent.click(screen.getByRole("button", { name: "Lend" }));
}

describe("Lend", () => {
  it("sends the due date, so the loan can become overdue", async () => {
    lend("2030-05-01");
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith("/v1/instances/{id}/lend", {
        params: { path: { id: "copy" } },
        body: { counterparty: "A friend", due_on: "2030-05-01" },
      }),
    );
  });

  it("leaves the date out when there is none", async () => {
    lend();
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith("/v1/instances/{id}/lend", {
        params: { path: { id: "copy" } },
        body: { counterparty: "A friend" },
      }),
    );
  });
});
