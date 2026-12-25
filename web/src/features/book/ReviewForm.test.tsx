import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { ReviewForm } from "./ReviewForm";

afterEach(cleanup);

describe("ReviewForm", () => {
  it("keeps the saved grade when only the comment changes", () => {
    const onSave = vi.fn();
    render(<ReviewForm grade={8} comment="Old note" onSave={onSave} />);
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "New note" } });
    fireEvent.click(screen.getByRole("button"));
    expect(onSave).toHaveBeenCalledWith({ grade: 8, comment: "New note" });
  });

  it("keeps the saved comment when only the grade changes", () => {
    const onSave = vi.fn();
    render(<ReviewForm comment="Old note" onSave={onSave} />);
    fireEvent.change(screen.getByRole("spinbutton"), { target: { value: "6" } });
    fireEvent.click(screen.getByRole("button"));
    expect(onSave).toHaveBeenCalledWith({ grade: 6, comment: "Old note" });
  });
});
