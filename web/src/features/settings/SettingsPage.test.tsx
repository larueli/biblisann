import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { AdminSettings, SettingsTabs } from "./SettingsPage";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children, to }: { children: React.ReactNode; to: string }) => (
    <a href={to}>{children}</a>
  ),
}));

const user = vi.hoisted(() => ({ is_admin: false }));
vi.mock("../auth/session", () => ({
  useSession: () => ({ data: { user } }),
  clearLocalData: vi.fn(),
}));

afterEach(cleanup);

const show = (ui: React.ReactElement) =>
  render(<QueryClientProvider client={new QueryClient()}>{ui}</QueryClientProvider>);

describe("settings", () => {
  it("offers administration to administrators only", () => {
    user.is_admin = false;
    show(<SettingsTabs />);
    expect(screen.queryByRole("link", { name: "Administration" })).toBeNull();
    cleanup();
    user.is_admin = true;
    show(<SettingsTabs />);
    expect(screen.getByRole("link", { name: "Administration" })).toBeInTheDocument();
  });

  it("shows no administration tool to other users who type the address", () => {
    user.is_admin = false;
    show(<AdminSettings />);
    expect(screen.getByRole("alert")).toHaveTextContent("administrators");
    expect(screen.queryByRole("button")).toBeNull();
  });
});
