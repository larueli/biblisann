import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fetchSession } from "../features/auth/session";

const user = { id: "u1", email: "user@example.org" };
const answer = (status: number, data?: unknown) =>
  vi.fn(
    async () =>
      new Response(JSON.stringify(data ?? {}), {
        status,
        headers: { "Content-Type": "application/json" },
      }),
  );
const unreachable = vi.fn(async () => {
  throw new TypeError("Failed to fetch");
});

beforeEach(() => localStorage.clear());
afterEach(() => vi.unstubAllGlobals());

describe("fetchSession", () => {
  it("opens as the last signed-in user when the server cannot be reached", async () => {
    vi.stubGlobal("fetch", answer(200, { user, csrf_token: "secret-token" }));
    await fetchSession();
    for (const down of [unreachable, answer(502)]) {
      vi.stubGlobal("fetch", down);
      expect(await fetchSession()).toEqual({ user, csrf_token: "", expires_at: "" });
    }
    expect(JSON.stringify(localStorage)).not.toContain("secret-token");
  });

  it("forgets the user once the server says the session is over", async () => {
    vi.stubGlobal("fetch", answer(200, { user, csrf_token: "t" }));
    await fetchSession();
    vi.stubGlobal("fetch", answer(401));
    expect(await fetchSession()).toBeNull();
    vi.stubGlobal("fetch", unreachable);
    expect(await fetchSession()).toBeNull();
  });
});
