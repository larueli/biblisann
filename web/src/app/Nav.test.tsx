import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../i18n";
import { MorePage, Shell } from "./Nav";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children, to }: { children: React.ReactNode; to: string }) => (
    <a href={to}>{children}</a>
  ),
}));
vi.mock("../offline/useOfflineSync", () => ({ useOfflineSync: () => undefined }));
vi.mock("../features/auth/session", () => ({
  isOffline: () => false,
  useSession: () => ({ data: undefined }),
  useAuthActions: () => ({ logout: { mutate: () => undefined } }),
}));
vi.mock("../features/library/currentLibrary", () => ({ useCurrentLibrary: () => "l1" }));
vi.mock("../features/home/LanguageSwitcher", () => ({ LanguageSwitcher: () => null }));
vi.mock("./Footer", () => ({ Footer: () => null }));

afterEach(cleanup);

describe("navigation", () => {
  it("puts reading in the phone bar", () => {
    render(<Shell>content</Shell>);
    const [, phone] = screen.getAllByRole("navigation", { name: "Main" });
    expect(
      within(phone as HTMLElement)
        .getAllByRole("link")
        .map((a) => a.getAttribute("href")),
    ).toEqual(["/", "/library", "/scan/$libraryId", "/reading", "/more"]);
  });

  it("keeps shelves one step away under More", () => {
    render(<MorePage />);
    expect(screen.getByRole("link", { name: "Shelves" })).toHaveAttribute("href", "/shelves");
  });
});
