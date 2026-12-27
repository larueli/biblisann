import { cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { ScanPage } from "./ScanPage";

const state = vi.hoisted(() => ({ csrf: "", flush: vi.fn(async () => 0) }));

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
  useParams: () => ({ libraryId: "l1" }),
  useSearch: () => ({}),
}));
vi.mock("../auth/session", () => ({
  isOffline: (s: { csrf_token: string } | undefined) => s?.csrf_token === "",
  useSession: () => ({ data: { user: { id: "u1" }, csrf_token: state.csrf } }),
}));
vi.mock("dexie-react-hooks", () => ({ useLiveQuery: () => [] }));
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
});
