import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { spine } from "../shelves/spine";
import { Cover } from "./Cover";

afterEach(cleanup);

const book = { id: "a", title: "Invented Title" };

describe("Cover", () => {
  it("shows the image when the book has one", () => {
    const { container } = render(<Cover book={{ ...book, src: "/v1/covers/c1" }} className="" />);
    expect(container.querySelector("img")?.getAttribute("src")).toBe("/v1/covers/c1");
  });

  it("otherwise draws a cover in the colour of its spine, without repeating the title as text", () => {
    const { container } = render(<Cover book={book} className="" />);
    const drawn = container.querySelector<HTMLElement>("[data-title]");
    expect(drawn?.dataset.title).toBe("Invented Title");
    expect(drawn?.textContent).toBe("");
    expect(drawn?.getAttribute("aria-hidden")).toBe("true");
    expect(drawn?.dataset.hue).toBe(String(spine(book.id, book.title, undefined).hue));
  });
});
