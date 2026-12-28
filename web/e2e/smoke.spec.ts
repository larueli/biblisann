import { expect, test } from "@playwright/test";

// Runs against a real server started with BIBLISANN_PROVIDERS=static and
// BIBLISANN_STATIC_PROVIDER_FILE=web/e2e/fixtures/books.json (see the CI e2e job and `make e2e`).

test("exposes an installable manifest and the OpenAPI document", async ({ request }) => {
  const manifest = await request.get("/manifest.webmanifest");
  expect(manifest.ok()).toBeTruthy();
  expect((await manifest.json()).name).toBe("Biblisann");
  const spec = await request.get("/openapi.json");
  expect((await spec.json()).openapi).toMatch(/^3\.1/);
});

test("scan to list: register, create a library, add a book by ISBN, find it", async ({ page }) => {
  const email = `e2e-${Date.now()}@example.org`;
  await page.goto("/");
  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByRole("heading", { name: "Biblisann", level: 1 })).toBeVisible();

  // A fresh instance opens on account creation; otherwise registration is closed.
  const create = page.getByRole("heading", { name: "Create an account" });
  test.skip(
    !(await create.waitFor({ timeout: 5000 }).then(
      () => true,
      () => false,
    )),
    "registration is closed on this instance",
  );
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill("tulips in the garden");
  await page.getByRole("button", { name: "Create an account" }).click();

  await page.getByLabel("Library name").fill("E2E home");
  await page.getByRole("button", { name: "Create library" }).click();
  await expect(page.getByRole("link", { name: "Scan" })).toBeVisible();

  await page.getByRole("link", { name: "Scan" }).click();
  await page.getByLabel("ISBN", { exact: true }).fill("978-2-07-061275-8");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByText("Added", { exact: true })).toBeVisible();

  await page.getByRole("link", { name: "Back to the library" }).click();
  await page.getByLabel("Search title, author, ISBN…").fill("petit prnce"); // typo on purpose
  await expect(page.getByText("Le Petit Prince")).toBeVisible();

  // The book has its own page, where the reading status is one tap.
  await page.getByRole("link", { name: /Le Petit Prince/ }).click();
  await expect(page.getByRole("heading", { name: "Le Petit Prince", level: 1 })).toBeVisible();
  const toRead = page.getByRole("button", { name: "To read", exact: true });
  await toRead.click();
  await expect(toRead).toHaveAttribute("aria-pressed", "true");

  // The copy can be described, and taken out of the library and back.
  await page.getByRole("button", { name: "Edit or remove" }).click();
  const mine = page.getByRole("region", { name: "My copy" });
  await mine.getByLabel("Notes").fill("Signed by the author");
  await mine.getByLabel("Format").selectOption("pocket");
  await mine.getByLabel("Price paid").fill("8,50");
  await mine.getByRole("button", { name: "Save" }).click();
  await expect(mine.getByRole("status")).toHaveText("Saved.");
  await expect(page.getByText("€8.50")).toBeVisible();
  // A file kept with the copy comes back as a download.
  await page
    .getByLabel("Add a file")
    .setInputFiles({ name: "receipt.txt", mimeType: "text/plain", buffer: Buffer.from("paid") });
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "receipt.txt" }).click();
  expect((await download).suggestedFilename()).toBe("receipt.txt");
  const book = page.url();
  await page.goto("/stats");
  await expect(page.getByRole("region", { name: "Formats" })).toContainText("Pocket");
  await page.goto(book);
  await page.getByRole("button", { name: "Edit or remove" }).click();
  await mine.getByRole("button", { name: "Remove this book" }).click();
  await mine.getByRole("button", { name: "Yes, remove it" }).click();
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(page.getByRole("heading", { name: "Le Petit Prince", level: 1 })).toBeVisible();

  // A label made on the book page narrows the library to the books that carry it.
  await page.getByRole("button", { name: "Labels of Le Petit Prince" }).click();
  await page.getByLabel("New label").fill("Signed");
  await page.getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("checkbox", { name: "Signed" })).toBeChecked();
  await page.getByRole("link", { name: "Back to the books" }).click();
  await page.getByLabel("Filter by label").selectOption({ label: "Signed" });
  await expect(page.getByRole("link", { name: /Le Petit Prince/ })).toBeVisible();
  // Filters combine: nothing carries the label and was abandoned.
  await page.getByLabel("Filter by reading status").selectOption("abandoned");
  await expect(page.getByText("No book matches.")).toBeVisible();
  await page.getByLabel("Filter by reading status").selectOption("");
  await page.getByLabel("Sort by").selectOption("title");
  await expect(page.getByRole("link", { name: /Le Petit Prince/ })).toBeVisible();
  await page.getByRole("link", { name: "Manage labels" }).click();
  await expect(page.getByRole("button", { name: "Delete Signed" })).toBeVisible();

  // Home shows what arrived last and what waits to be read.
  await page.getByRole("link", { name: "Home" }).click();
  await expect(page.getByRole("region", { name: "Recently added" })).toContainText(
    "Le Petit Prince",
  );
  await expect(page.getByRole("region", { name: "My reading" })).toContainText("To read");

  // Shelf view: create a place, then move the book onto it from the shelf screen.
  await page.getByRole("link", { name: "Shelves" }).click();
  await page.getByLabel("Place name").fill("Living room shelf");
  await page.getByRole("button", { name: "Add place" }).click();
  // Places are walked level by level, and the phone's back button goes up again.
  await page.getByRole("button", { name: "Living room shelf" }).click();
  await expect(page).toHaveURL(/\/shelves\?place=/);
  await page.goBack();
  await expect(page).toHaveURL(/\/shelves$/);
  await page.getByRole("button", { name: "Living room shelf" }).click();
  const unplaced = page.getByRole("region", { name: "Books without a place" });
  await unplaced.getByRole("button", { name: "Le Petit Prince" }).click();
  await page.getByLabel("Move to").selectOption({ label: "Living room shelf" });
  await expect(
    page
      .getByRole("region", { name: "Living room shelf" })
      .getByRole("button", { name: "Le Petit Prince" }),
  ).toBeVisible();
  await expect(unplaced.getByRole("button", { name: "Le Petit Prince" })).toHaveCount(0);

  // A place label opens the app on scanning in that place.
  const id = new URL(page.url()).searchParams.get("place") ?? "";
  await page.goto(`/p/${id}`);
  await expect(page).toHaveURL(new RegExp(`/scan/.+place=${id}`));
  await page.getByRole("link", { name: "Back to the library" }).click();

  // Administration screens: a user group, then a custom permission profile on the library.
  await page.getByRole("link", { name: "Settings" }).click();
  await page.getByRole("link", { name: "Administration" }).click();
  await page.getByLabel("New group name").fill("Family");
  await page.getByRole("button", { name: "Create group" }).click();
  await expect(page.getByRole("button", { name: "Family" })).toBeVisible();
  await page.getByRole("link", { name: "Sharing" }).click();
  await page.locator("summary", { hasText: "E2E home" }).click(); // opens the sharing panel of the library
  await page.getByLabel("Profile name").fill("Contributor");
  await page.getByRole("button", { name: "Create the profile" }).click();
  await expect(page.getByText("Contributor")).toBeVisible();

  // On a phone the navigation moves to a bottom bar, and the rest sits under "More".
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole("link", { name: "More" }).click();
  await page.getByRole("link", { name: "Lists" }).click();
  await expect(page).toHaveURL(/\/lists$/);
  // Nothing is graded yet, so this search asks no outside service.
  await page.getByRole("link", { name: "More" }).click();
  await page.getByRole("link", { name: "Discover" }).click();
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByText(/^Searched on/)).toBeVisible();

  // With no network the installed app still opens, answers "do I own this?" and keeps the scans.
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  await page.context().setOffline(true);
  await page.reload();
  await expect(page.getByRole("status")).toContainText("cannot be reached");
  await page.getByRole("link", { name: "Scan" }).click();
  const isbn = page.getByLabel("ISBN", { exact: true });
  const add = page.getByRole("button", { name: "Add", exact: true });
  await isbn.fill("9782070612758");
  await add.click();
  await expect(page.getByText(/^You already own/)).toBeVisible();
  await isbn.fill("9780306406157");
  await add.click();
  await expect(page.getByText(/^Added to the queue/)).toBeVisible();
  await page.context().setOffline(false);
  await expect(page.getByRole("listitem").filter({ hasText: "Fixture Handbook" })).toContainText(
    "Added",
    { timeout: 30_000 },
  );

  // A book no source knows is typed in, keeps its ISBN, and is recognised the next time.
  await isbn.fill("9780131103627");
  await add.click();
  await page.getByRole("button", { name: "Type it in" }).click();
  // A picture of the cover is read in the browser, with nothing fetched from anywhere else.
  const outside: string[] = [];
  page.on("request", (r) => {
    const url = new URL(r.url());
    if (url.protocol.startsWith("http") && url.host !== new URL(page.url()).host)
      outside.push(url.host);
  });
  const cover = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 600;
    canvas.height = 800;
    const g = canvas.getContext("2d");
    if (!g) return "";
    g.fillStyle = "#fff";
    g.fillRect(0, 0, 600, 800);
    g.fillStyle = "#000";
    g.textAlign = "center";
    g.font = "bold 56px sans-serif";
    g.fillText("THE ORCHARD", 300, 200);
    g.font = "40px sans-serif";
    g.fillText("Ada Invented", 300, 600);
    return canvas.toDataURL("image/png").split(",")[1] ?? "";
  });
  await page.getByLabel("Read from the cover").setInputFiles({
    name: "cover.png",
    mimeType: "image/png",
    buffer: Buffer.from(cover, "base64"),
  });
  await expect(page.getByRole("button", { name: /Use “.*ORCHARD.*” as title/ })).toBeVisible({
    timeout: 60_000,
  });
  await page.getByRole("button", { name: /Use “Ada.*” as author/ }).click();
  await expect(page.getByLabel("Authors, separated by commas")).toHaveValue(/Ada Invented/);
  expect(outside).toEqual([]);
  await page.getByLabel("Title", { exact: true }).fill("A Book Typed By Hand");
  await page.getByLabel("Authors, separated by commas").fill("Ada Invented");
  await page.getByRole("button", { name: "Add the book" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Added “A Book" })).toBeVisible();
  await isbn.fill("9780131103627");
  await add.click();
  await expect(page.getByText("You already own “A Book Typed By Hand”.")).toBeVisible();

  // Signing out leaves the page at once, with no further click.
  await page.getByRole("link", { name: "Back to the library" }).click();
  await page.getByRole("link", { name: "More" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login$/);
});

// The API viewers are hosted by the server itself and must work under its Content-Security-Policy.
for (const viewer of ["swagger", "redoc", "elements", "scalar"]) {
  test(`API documentation viewer: ${viewer}`, async ({ page }) => {
    const violations: string[] = [];
    const errors: string[] = [];
    page.on("console", (m) => {
      // Redoc tries to show its "powered by" logo from cdn.redoc.ly: the policy blocks it, as intended.
      if (/content security policy/i.test(m.text())) {
        if (!m.text().includes("cdn.redoc.ly")) violations.push(m.text());
      } else if (m.type() === "error") errors.push(m.text());
    });
    page.on("pageerror", (e) => errors.push(String(e)));
    await page.goto(`/docs/${viewer}.html`);
    await expect(page.getByText("Biblisann API").first(), errors.join(" | ")).toBeVisible({
      timeout: 20_000,
    });
    // An operation is listed. On a large spec Swagger UI only draws what is near the screen, so this
    // must accept the first one.
    await expect(
      page.getByText(/list-libraries|\/v1\/about|\/v1\/libraries|Libraries/i).first(),
    ).toBeAttached({
      timeout: 20_000,
    });
    expect(violations).toEqual([]);
  });
}

test("probe routes and the spec variants answer without authentication", async ({ request }) => {
  for (const path of [
    "/livez",
    "/healthz",
    "/readyz",
    "/startupz",
    "/health",
    "/openapi.yaml",
    "/openapi-3.0.json",
    "/docs/",
  ]) {
    expect((await request.get(path)).ok(), path).toBeTruthy();
  }
  expect((await request.get("/metrics")).status()).toBe(404); // no token and not public: the route does not exist
});
