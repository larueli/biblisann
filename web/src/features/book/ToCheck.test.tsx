import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { ToCheck } from "./ToCheck";

const put = vi.hoisted(() => vi.fn(async () => ({ data: {} })));
vi.mock("../../api/client", () => ({ problemMessage: () => "", api: { PUT: put } }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const copy = {
  id: "copy",
  edition_id: "ed",
  library_id: "home",
  place_id: "attic",
  kind: "print" as const,
  condition: "worn",
  notes: "blue spine",
  acquired_on: "2026-01-02",
  to_check: true,
  format: "" as const,
  created_at: "",
  updated_at: "",
};

function show(canEdit: boolean) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ToCheck copy={copy} canEdit={canEdit} />
    </QueryClientProvider>,
  );
}

describe("ToCheck", () => {
  it("confirms the book without losing what is known about the copy", async () => {
    show(true);
    fireEvent.click(screen.getByRole("button", { name: "It is the right book" }));
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith("/v1/instances/{id}", {
        params: { path: { id: "copy" } },
        body: {
          edition_id: "ed",
          place_id: "attic",
          kind: "print",
          condition: "worn",
          notes: "blue spine",
          acquired_on: "2026-01-02",
          to_check: false,
        },
      }),
    );
  });

  it("only says so to a reader", () => {
    show(false);
    expect(screen.getByText(/added from its title/i)).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });
});
