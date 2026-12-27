import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../i18n";
import { PhotoPage } from "./PhotoPage";

const host = vi.hoisted(() => ({ value: "model.example.org" }));
const get = vi.hoisted(() =>
  vi.fn(async (path: string) => {
    if (path === "/v1/shelf-photo") return { data: { model_host: host.value } };
    if (path === "/v1/libraries/{id}/places")
      return { data: [{ id: "attic", name: "Attic", kind: "shelf" }] };
    return { data: [] };
  }),
);
const post = vi.hoisted(() =>
  vi.fn(async (path: string, init: { body: { title?: string } }) => {
    if (path === "/v1/libraries/{id}/shelf-photo")
      return {
        data: {
          books: [
            { title: "The Glass Orchard", authors: ["Ada Invented"] },
            { title: "Unsigned Spine", authors: [] },
            { title: "Not Mine", authors: ["Someone"] },
          ],
        },
      };
    return { data: { status: init.body.title === "Unsigned Spine" ? "already_owned" : "added" } };
  }),
);
vi.mock("../../api/client", () => ({
  problemMessage: () => "",
  api: { GET: get, POST: post },
}));
vi.mock("./shrink", () => ({ shrink: async () => new Blob(["jpeg"], { type: "image/jpeg" }) }));
vi.mock("@tanstack/react-router", () => ({
  useParams: () => ({ libraryId: "home" }),
  Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));

afterEach(() => {
  host.value = "model.example.org";
  cleanup();
  vi.clearAllMocks();
});

function show() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <PhotoPage />
    </QueryClientProvider>,
  );
}

const added = () => post.mock.calls.filter(([path]) => path === "/v1/libraries/{id}/books");

describe("PhotoPage", () => {
  it("says where the photo goes, and adds only what was reviewed", async () => {
    show();
    expect(await screen.findByText(/model\.example\.org/)).toBeInTheDocument();
    await screen.findByRole("option", { name: "Attic" });
    fireEvent.change(screen.getByLabelText("Where are these books?"), {
      target: { value: "attic" },
    });
    fireEvent.change(screen.getByLabelText("Photo of the shelf"), {
      target: { files: [new File(["x"], "shelf.jpg", { type: "image/jpeg" })] },
    });

    expect(await screen.findByDisplayValue("The Glass Orchard")).toBeInTheDocument();
    expect(post).toHaveBeenCalledWith(
      "/v1/libraries/{id}/shelf-photo",
      expect.objectContaining({
        params: { path: { id: "home" }, query: { host: "model.example.org" } },
      }),
    );
    expect(added()).toHaveLength(0);

    // A book without an author cannot be added until one is typed; an unticked one is left out.
    expect(screen.getByRole("button", { name: "Add 2 books" })).toBeInTheDocument();
    const authors = screen.getAllByLabelText("Authors");
    fireEvent.change(authors[1] as HTMLElement, { target: { value: "A. Writer, B. Writer" } });
    fireEvent.click(screen.getByRole("checkbox", { name: "Add Not Mine" }));
    fireEvent.click(screen.getByRole("button", { name: "Add 2 books" }));

    await waitFor(() => expect(added()).toHaveLength(2));
    expect(added()[1]?.[1]).toMatchObject({
      params: { path: { id: "home" } },
      body: { title: "Unsigned Spine", authors: ["A. Writer", "B. Writer"], place_id: "attic" },
    });
    expect(await screen.findByText("Added, to check")).toBeInTheDocument();
    expect(screen.getByText("You already have it")).toBeInTheDocument();
  });

  it("is off without a vision model", async () => {
    host.value = "";
    show();
    expect(await screen.findByText(/reads no photos/)).toBeInTheDocument();
    expect(screen.queryByLabelText("Photo of the shelf")).toBeNull();
  });
});
