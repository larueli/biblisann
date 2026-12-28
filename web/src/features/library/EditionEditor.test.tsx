import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { EditionEditor } from "./EditionEditor";

const api = vi.hoisted(() => ({
  GET: vi.fn(async (path: string) =>
    path === "/v1/editions/{id}"
      ? {
          data: {
            title: "Harbour",
            authors: ["Jane Doe"],
            series_name: "Tides",
            series_position: 2,
            publisher: "Quay Press",
            published_year: 1999,
            language: "fr",
            contributors: [{ name: "Tess Turner", role: "translator" }],
          },
        }
      : { data: [{ id: "a1", name: "Imogen Vasquez" }] },
  ),
  PATCH: vi.fn(async () => ({})),
  POST: vi.fn(async () => ({})),
  PUT: vi.fn(async () => ({})),
}));
vi.mock("../../api/client", () => ({ problemMessage: () => "invalid", api }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const show = (isAdmin = true) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <EditionEditor editionId="e1" isAdmin={isAdmin} />
    </QueryClientProvider>,
  );
const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const save = () => press("Save");
const sent = (body: unknown) =>
  waitFor(() =>
    expect(api.PATCH).toHaveBeenCalledWith("/v1/editions/{id}", {
      params: { path: { id: "e1" } },
      body,
    }),
  );

describe("EditionEditor", () => {
  it("edits one field per author, so a comma stays part of a name", async () => {
    show();
    await screen.findByDisplayValue("Jane Doe");
    press("Add an author");
    type("Author 2", "Vasquez, Imogen");
    save();
    await sent({ authors: ["Jane Doe", "Vasquez, Imogen"] });
  });

  it("proposes existing names while typing", async () => {
    show();
    await screen.findByDisplayValue("Jane Doe");
    type("Author 1", "Imo");
    await waitFor(() =>
      expect(document.querySelector('datalist option[value="Imogen Vasquez"]')).not.toBeNull(),
    );
    expect(api.GET).toHaveBeenCalledWith("/v1/authors", { params: { query: { q: "Imo" } } });
  });

  it("keeps the position in the series when only the series changes", async () => {
    show();
    await screen.findByDisplayValue("Tides");
    type("Series", "Estuaries");
    save();
    await sent({ series_name: "Estuaries", series_position: 2 });
  });

  it("sends only the fields that changed", async () => {
    show(false);
    await screen.findByDisplayValue("Quay Press");
    type("Publisher", "Harbour Editions ");
    type("Year", "");
    type("Language", "en");
    save();
    await sent({ publisher: "Harbour Editions", published_year: 0, language: "en" });
  });

  it("leaves excluding from refreshes to administrators", async () => {
    show(false);
    await screen.findByDisplayValue("Jane Doe");
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(screen.getByRole("button", { name: "Refresh from providers" })).toBeDefined();
  });

  it("sends the month and day of the release", async () => {
    show(false);
    await screen.findByDisplayValue("1999");
    type("Month", "5");
    type("Day", "12");
    save();
    await sent({ published_month: 5, published_day: 12 });
  });

  it("sends the whole list of contributors when one changes", async () => {
    show(false);
    await screen.findByDisplayValue("Tess Turner");
    press("Add a contributor");
    type("Role 2", "other");
    type("Name 2", "Mo Maker");
    type("What they did 2", "Maps");
    save();
    await sent({
      contributors: [
        { name: "Tess Turner", role: "translator" },
        { name: "Mo Maker", role: "other", label: "Maps" },
      ],
    });
  });

  it("can remove a contributor", async () => {
    show(false);
    await screen.findByDisplayValue("Tess Turner");
    press("Remove contributor 1");
    save();
    await sent({ contributors: [] });
  });

  it("sends the publisher's price with its currency", async () => {
    show(false);
    await screen.findByDisplayValue("Quay Press");
    type("Publisher's price", "8,70");
    save();
    await sent({ list_price: { amount: "8.70", currency: "EUR" } });
  });
});
