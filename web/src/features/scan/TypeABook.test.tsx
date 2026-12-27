import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { TypeABook } from "./TypeABook";

const post = vi.hoisted(() => vi.fn());

vi.mock("../../api/client", () => ({
  problemMessage: () => "request failed",
  api: {
    GET: vi.fn(async () => ({
      data: [
        { id: "room", name: "Study", position: 0 },
        { id: "shelf", name: "Shelf 2", position: 0, parent_id: "room" },
      ],
    })),
    POST: post,
  },
}));

afterEach(() => {
  cleanup();
  post.mockReset();
});

const added = vi.fn();

function show(props: { isbn?: string; placeId?: string } = {}) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <TypeABook libraryId="l1" onAdded={added} {...props} />
    </QueryClientProvider>,
  );
}

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const request = (call: number) => post.mock.calls[call]?.[1];

describe("TypeABook", () => {
  it("adds the book with its ISBN and place, as checked", async () => {
    post.mockResolvedValue({ data: { status: "added" } });
    show({ isbn: "9780306406157", placeId: "shelf" });
    await screen.findByRole("option", { name: "Shelf 2" });
    type("Title", " The Glass Orchard ");
    type("Authors, separated by commas", "Ada Invented, Bo Invented");
    press("Add the book");
    await waitFor(() => expect(added).toHaveBeenCalledWith("The Glass Orchard"));
    expect(post.mock.calls[0]?.[0]).toBe("/v1/libraries/{id}/books");
    expect(request(0).body).toEqual({
      title: "The Glass Orchard",
      authors: ["Ada Invented", "Bo Invented"],
      isbn: "9780306406157",
      place_id: "shelf",
      checked: true,
    });
  });

  it("asks before adding a second copy", async () => {
    post.mockResolvedValueOnce({ data: { status: "already_owned" } });
    post.mockResolvedValueOnce({ data: { status: "added" } });
    show();
    type("Title", "The Glass Orchard");
    type("Authors, separated by commas", "Ada Invented");
    press("Add the book");
    fireEvent.click(await screen.findByRole("button", { name: "Add another copy" }));
    await waitFor(() => expect(post).toHaveBeenCalledTimes(2));
    expect(request(0).body.allow_duplicate).toBeUndefined();
    expect(request(1).body.allow_duplicate).toBe(true);
    expect(request(1).params.header).not.toEqual(request(0).params.header);
  });

  it("repeats a failed request under the same key", async () => {
    post.mockResolvedValue({ error: {} });
    show();
    type("Title", "The Glass Orchard");
    type("Authors, separated by commas", "Ada Invented");
    press("Add the book");
    await screen.findByRole("alert");
    press("Add the book");
    await waitFor(() => expect(post).toHaveBeenCalledTimes(2));
    expect(request(1).params.header).toEqual(request(0).params.header);
  });

  it("refuses a mistyped ISBN before sending anything", async () => {
    show();
    type("Title", "The Glass Orchard");
    type("Authors, separated by commas", "Ada Invented");
    type("ISBN (optional)", "9780306406158");
    press("Add the book");
    expect(await screen.findByRole("alert")).toHaveTextContent("not a book barcode");
    expect(post).not.toHaveBeenCalled();
  });
});
