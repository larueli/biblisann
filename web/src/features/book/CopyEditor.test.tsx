import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { CopyEditor } from "./CopyEditor";

const calls = vi.hoisted(() => ({
  put: vi.fn(async () => ({ data: {} })),
  del: vi.fn(async () => ({ response: { ok: true } })),
}));
vi.mock("../../api/client", () => ({
  problemMessage: () => "request failed",
  api: {
    PUT: calls.put,
    DELETE: calls.del,
    GET: vi.fn(async () => ({
      data: [
        { id: "study", name: "Study", position: 0 },
        { id: "attic", name: "Attic", position: 0 },
      ],
    })),
  },
}));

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
  condition: "ok",
  notes: "blue spine",
  acquired_on: "2026-01-02",
  to_check: false,
  format: "" as const,
  created_at: "",
  updated_at: "",
};

const removed = vi.fn();

function show() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <CopyEditor copy={copy} onRemoved={removed} />
    </QueryClientProvider>,
  );
}

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));

describe("CopyEditor", () => {
  it("saves what is changed about the copy and keeps the rest", async () => {
    show();
    await screen.findByRole("option", { name: "Study" });
    type("Notes", "signed");
    type("Condition", "damaged");
    type("Got on", "");
    type("Place", "study");
    press("Save");
    await waitFor(() =>
      expect(calls.put).toHaveBeenCalledWith("/v1/instances/{id}", {
        params: { path: { id: "copy" } },
        body: {
          edition_id: "ed",
          place_id: "study",
          kind: "print",
          condition: "damaged",
          notes: "signed",
          format: "",
          price: { amount: "" },
        },
      }),
    );
    expect(await screen.findByRole("status")).toHaveTextContent("Saved.");
  });

  it("saves the binding and the price, and remembers the currency", async () => {
    show();
    type("Format", "pocket");
    type("Price paid", "8,5");
    type("Currency", "chf");
    press("Save");
    await waitFor(() =>
      expect(calls.put).toHaveBeenCalledWith("/v1/instances/{id}", {
        params: { path: { id: "copy" } },
        body: expect.objectContaining({
          format: "pocket",
          price: { amount: "8.5", currency: "CHF" },
        }),
      }),
    );
    await screen.findByRole("status");
    expect(localStorage.getItem("biblisann.currency")).toBe("CHF");
  });

  it("removes the copy only once confirmed", async () => {
    show();
    press("Remove this book");
    expect(calls.del).not.toHaveBeenCalled();
    press("Keep it");
    press("Remove this book");
    press("Yes, remove it");
    await waitFor(() => expect(removed).toHaveBeenCalledOnce());
    expect(calls.del).toHaveBeenCalledWith("/v1/instances/{id}", {
      params: { path: { id: "copy" } },
    });
  });
});
