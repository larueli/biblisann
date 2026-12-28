import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { Board } from "./Bookcase";

vi.mock("../../api/client", () => ({
  api: {
    GET: vi.fn(async () => ({
      data: { items: [{ id: "i1", title: "Zine", authors: [], spine_id: "f1" }] },
    })),
  },
}));

afterEach(cleanup);

function show(photos: boolean) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Board
        libraryId="l"
        placeId="p"
        label="Shelf"
        photos={photos}
        selected={null}
        onSelect={() => {}}
        onDropBook={() => {}}
      />
    </QueryClientProvider>,
  );
}

const photo = (book: HTMLElement) => book.querySelector("img");

describe("a book on a shelf", () => {
  it("is drawn with the photo of its spine", async () => {
    show(true);
    const book = await screen.findByRole("button", { name: "Zine" });
    expect(photo(book)).toHaveAttribute("src", "/v1/files/f1/content");
    expect(photo(book)).toHaveAttribute("loading", "lazy");
    expect(book).not.toHaveTextContent("Zine");
  });

  it("is drawn as usual when photos are off", async () => {
    show(false);
    const book = await screen.findByRole("button", { name: "Zine" });
    expect(photo(book)).toBeNull();
    expect(book).toHaveTextContent("Zine");
  });

  it("falls back to the drawing when the photo does not load", async () => {
    show(true);
    const book = await screen.findByRole("button", { name: "Zine" });
    fireEvent.error(photo(book) as HTMLImageElement);
    expect(photo(book)).toBeNull();
    expect(book).toHaveTextContent("Zine");
  });
});
