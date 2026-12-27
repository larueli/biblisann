import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useAuthActions } from "./session";

vi.mock("../../api/client", () => ({
  api: { POST: vi.fn(async () => ({ response: { ok: true } })) },
  problemMessage: () => "request failed",
  setCsrfToken: vi.fn(),
}));

afterEach(() => vi.unstubAllGlobals());

describe("signing out", () => {
  it("leaves for the sign-in page without waiting for another click", async () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { assign });
    const qc = new QueryClient();
    const { result } = renderHook(() => useAuthActions(), {
      wrapper: ({ children }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>,
    });
    result.current.logout.mutate();
    await waitFor(() => expect(assign).toHaveBeenCalledWith("/login"));
  });
});
