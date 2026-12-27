import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../i18n";
import { offerUpdate, UpdateNotice } from "./UpdateNotice";

afterEach(cleanup);

describe("UpdateNotice", () => {
  it("offers a new version once there is one, and loads it on request", () => {
    render(<UpdateNotice />);
    expect(screen.queryByRole("status")).toBeNull();
    const load = vi.fn();
    act(() => offerUpdate(load));
    expect(load).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Reload" }));
    expect(load).toHaveBeenCalledOnce();
  });
});
