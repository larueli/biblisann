import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { NamesPage } from "./NamesPage";

const pair = {
  a: { id: "keep", name: "Jane Doe", books: 2, titles: ["Delta", "Harbour"] },
  b: { id: "other", name: "Jane Do", books: 1, titles: ["Estuary"] },
};

const api = vi.hoisted(() => ({
  GET: vi.fn(),
  POST: vi.fn(async (): Promise<{ error?: unknown }> => ({})),
  PATCH: vi.fn(async (): Promise<{ error?: unknown }> => ({})),
  DELETE: vi.fn(async (): Promise<{ error?: unknown }> => ({})),
}));
vi.mock("../../api/client", () => ({ problemMessage: () => "name taken", api }));

const user = vi.hoisted(() => ({ is_admin: true }));
vi.mock("../auth/session", () => ({ useSession: () => ({ data: { user } }) }));
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children, to }: { children: React.ReactNode; to: string }) => (
    <a href={to}>{children}</a>
  ),
}));

api.GET.mockImplementation(async (path: string) => {
  if (path === "/v1/admin/names/{kind}/duplicates") return { data: [pair] };
  if (path === "/v1/authors") return { data: [{ id: "keep", name: "Jane Doe" }] };
  return {
    data: {
      id: "keep",
      name: "Jane Doe",
      books: 2,
      titles: ["Delta", "Harbour"],
      spellings: ["Doe, Jane", "Jane Doe", "J. Doe"],
    },
  };
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  user.is_admin = true;
});

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NamesPage />
    </QueryClientProvider>,
  );
const press = (name: string | RegExp, scope: HTMLElement = document.body) =>
  fireEvent.click(within(scope).getByRole("button", { name }));
const path = (kind: string, id: string) => ({ params: { path: { kind, id } } });

describe("NamesPage", () => {
  it("merges a pair only after confirmation, into the name chosen", async () => {
    show();
    await screen.findByText("Estuary");
    press("Keep “Jane Doe”");
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("cannot be undone");
    expect(api.POST).not.toHaveBeenCalled();
    press("Merge", dialog);
    await waitFor(() =>
      expect(api.POST).toHaveBeenCalledWith("/v1/admin/names/{kind}/{id}/merge", {
        ...path("authors", "keep"),
        body: { other_id: "other" },
      }),
    );
  });

  it("remembers that two names are not the same", async () => {
    show();
    await screen.findByText("Estuary");
    press("Not the same");
    await waitFor(() =>
      expect(api.POST).toHaveBeenCalledWith("/v1/admin/names/{kind}/{id}/not-same", {
        ...path("authors", "keep"),
        body: { other_id: "other" },
      }),
    );
  });

  it("renames a record and forgets its old spellings, but not the name in use", async () => {
    show();
    fireEvent.click(await screen.findByRole("button", { name: "Edit Jane Doe" }));
    const field = await screen.findByLabelText("Name");
    fireEvent.change(field, { target: { value: "Jane Q. Doe" } });
    api.PATCH.mockResolvedValueOnce({ error: {} });
    press("Rename");
    expect(await screen.findByRole("alert")).toHaveTextContent("name taken");
    expect(api.PATCH).toHaveBeenCalledWith("/v1/admin/names/{kind}/{id}", {
      ...path("authors", "keep"),
      body: { name: "Jane Q. Doe" },
    });
    expect(screen.queryByRole("button", { name: "Forget Jane Doe" })).toBeNull();
    press("Forget J. Doe");
    await waitFor(() =>
      expect(api.DELETE).toHaveBeenCalledWith("/v1/admin/names/{kind}/{id}/spellings", {
        params: { path: { kind: "authors", id: "keep" }, query: { name: "J. Doe" } },
      }),
    );
  });

  it("is for administrators", () => {
    user.is_admin = false;
    show();
    expect(screen.getByRole("alert")).toHaveTextContent("administrators");
    expect(api.GET).not.toHaveBeenCalled();
  });
});
