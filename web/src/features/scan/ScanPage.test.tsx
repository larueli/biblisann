import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { ScanPage } from "./ScanPage";

const state = vi.hoisted(() => ({
  csrf: "",
  flush: vi.fn(async () => 0),
  outbox: [] as { key: string; isbn13: string; status: string }[],
}));

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
  useParams: () => ({ libraryId: "l1" }),
  useSearch: () => ({}),
}));
vi.mock("../auth/session", () => ({
  isOffline: (s: { csrf_token: string } | undefined) => s?.csrf_token === "",
  useSession: () => ({ data: { user: { id: "u1" }, csrf_token: state.csrf } }),
}));
vi.mock("dexie-react-hooks", () => ({ useLiveQuery: () => state.outbox }));
vi.mock("./TypeABook", () => ({
  TypeABook: ({ isbn }: { isbn?: string }) => <p>typing {isbn ?? "without ISBN"}</p>,
}));
vi.mock("../../offline/db", () => ({ dbForUser: () => ({}) }));
vi.mock("../../offline/sync", () => ({
  enqueueScan: vi.fn(),
  flushOutbox: state.flush,
  ownedLocally: vi.fn(async () => []),
  reconcileLibraries: vi.fn(async () => undefined),
  syncIndex: vi.fn(async () => 0),
}));
vi.mock("./scanner", () => ({ createDetector: () => ({ detect: async () => [] }) }));
vi.mock("./BulkIsbns", () => ({ BulkIsbns: () => null }));
vi.mock("../photo/PhotoLink", () => ({ PhotoLink: () => null }));

afterEach(cleanup);

describe("ScanPage", () => {
  // A server that was down and came back fires no "online" event: the device never lost its network.
  it("sends the waiting scans once the server answers again", async () => {
    const { rerender } = render(<ScanPage />);
    await Promise.resolve();
    state.flush.mockClear(); // whatever was tried while the server was away does not count
    state.csrf = "token";
    rerender(<ScanPage />);
    await waitFor(() => expect(state.flush).toHaveBeenCalledOnce());
  });

  it("offers to type a book in, with the ISBN no source knew", () => {
    state.csrf = "token";
    state.outbox = [{ key: "k1", isbn13: "9780306406157", status: "not_found" }];
    render(<ScanPage />);
    fireEvent.click(screen.getByRole("button", { name: "Type a book in" }));
    expect(screen.getByText("typing without ISBN")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Type it in" }));
    expect(screen.getByText("typing 9780306406157")).toBeInTheDocument();
    state.outbox = [];
  });
});
