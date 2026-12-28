# Organise, lend and automate

## Home

![Home screen](../assets/screenshots/home.png)

**Home** shows loans that are late, the books you are reading, what was added last to the chosen library, and a few reading figures. The book grid, search and library selector are under **Library**.

## What to read next

**Home** suggests unread books of your libraries and says why: the next volume of a series you are reading, a book you marked to read, another book by an author you graded 8 or more, one on a list, one sharing a label with books you liked, or one that has waited over a year. Nothing leaves your server for this.

## Adding a book by title and author

When a book has no barcode, or no source knows its ISBN, type it in: on the **Scan** screen, **Type a book in** (or **Type it in** next to an unknown scan) asks for the title, the authors and, if it has one, the ISBN. Keep the ISBN when the book has one: scanning it again then says you own it, and a refresh from the providers leaves your title and authors alone. To save typing, **Read from the cover** takes a picture, reads it on your device, and lists the lines it found: tap **Title** or **Author** next to the ones you want, then correct them. It needs no internet, only your server; the first time, your device downloads about 21 MB from it. Lettering that is small or decorative may be misread. The entry is shared by every library on the server, like all book data.

A program or an assistant can also add a book by title and author, for instance from a photo of its spine: `POST /v1/libraries/{id}/books`, or the `add_book_by_title` tool of the MCP server. An assistant that can see images can fill a library from photos of your shelves this way. Nothing is looked up, so the book has no cover or publisher, and it is marked **To check**. Open it and press **It is the right book** once you have looked; **Only books to check** above the library lists what is left. A book you already own under the same title and author is not added twice unless you ask for it.

## Adding from a photo

When the server has a vision model, the scan screen offers **Add from a photo**. Pick or take a picture of a shelf, choose where those books stand, and check the list that comes back: correct titles and authors, untick what you do not want, then add. A book needs an author to be added. The books are marked **To check**, like any added by title and author. A closer photo of fewer books reads better than a whole bookcase. Phones that save pictures in a format the browser cannot open (HEIC on some) need to be set to JPEG.

## Discover

**Discover** (under **More** on a phone) finds books to read or to get when you press **Search**, at most 10 times a day. The results stay until you search again.

- **Missing volumes** of the series in your libraries.
- **Other books by authors** you graded 8 or more, found in Open Library (the author's name is sent to it). Disabling the `openlibrary` provider turns this off.
- **A language model**, if the person running your server configured one. It is asked only after you press **Allow**: it then receives the titles, authors, series, your grades and reading status of the books in your libraries, and no names of people, email addresses, notes, loans or places. It may pick unread books from your shelves or name others; a book you do not have is shown only if Open Library knows it. **Stop sending** withdraws your agreement, which also lapses if the model moves to another address.

**Add to wishlist** keeps a proposal; a shop link appears if your server has one configured.

## Reading, grades, lists

![A book page with reading status, grade and comment](../assets/screenshots/book.png)

Open a book to set its status (to read, reading, read, abandoned), a grade from 1 to 10 and a comment. These are yours alone. Grades from outside (critics, providers) are shown separately once available.

**Reading** lists what you are reading, what you want to read, what you finished (year by year, with how many each year) and what you abandoned.

![The reading screen](../assets/screenshots/reading.png)

Each time you read a book is kept with its own dates, so reading it again does not overwrite the earlier one. On the book's page you can change the dates of a reading, delete it, or **add a past reading**; dates you do not remember can stay empty. A reading you never finished is dropped if you set the book back to *to read* or clear its status.

On a phone, **Shelves**, lists, loans and settings are under **More**.

Every account has a **wishlist**; **Lists** can hold books you do not own. Items you already own (any edition) are flagged. Under **Missing volumes**, one click adds every missing volume of a series to your wishlist.

## Finding books

The **Library** page searches by title, author, publisher or ISBN, and narrows the books by your reading status (including "no status yet"), by place and by label. Filters combine. **Sort by** orders them by title, author, series or arrival; "by author" uses the name as written, so usually the first name. On a book page, an author's name lists their books in the library.

## Authors and series

Two spellings that differ only in capitals, accents, punctuation or spacing are one author or series, as are "Doe, Jane" and "Jane Doe". Books are shown under the spelling already known.

Administrators tidy them under *Settings > Administration > Authors and series*. These changes apply to every library of the server.

![Possible duplicates, and editing one author](../assets/screenshots/names.png)

- **Possible duplicates** lists names that look alike: a typo, the same words in another order, or an initial ("J. Doe" and "Jane Doe"). Nothing is merged on its own. Choose which name to keep, or **Not the same**, and the pair is not suggested again.
- **Find a name** renames an author or series on every book, forgets a spelling (books added later no longer join it), or merges another name that was not suggested. A merge cannot be undone.

The book edit form proposes existing names while you type, and after a scan an administrator is told when a new name looks like an existing one.

On a database created with the `C` locale (the CloudNativePG default), typos in names written outside the Latin alphabet are not suggested. Other word order and initials still are.

## Your copies

On a book page, **Edit or remove** changes where the copy is, when you got it, its condition, whether it is on paper or an e-book, its format (hardcover, pocket, comic album and so on), what you paid for it and in which currency, and your notes. Everyone who can see the library sees the price. **Remove this book** takes the copy out of the library; **Undo** on the next screen brings it back. Both need the right to edit the library.

## Pictures and files

On a book page you can keep a photo of the back cover and of the spine, and any file: a receipt, a list, a scan. A place (on **Shelves**, once you open it) takes files too. Everyone who can see the library sees them; adding and removing needs the right to edit. Before a back cover or spine photo is sent you can turn it and crop it; on **Shelves**, books are then drawn with the photo of their spine, unless you turn **Spine photos** off (remembered on each device). Photos are reduced to 2048 pixels (1024 for a cropped cover) and saved again without their location or other hidden data. Every other file is kept exactly as it is, hidden data included, and is only ever downloaded; so is a picture the server cannot read, such as a very large one. Only share a library with people whose files you would open. Your administrator sets how large they can be. Library and account exports include them.

## Statistics

The **Statistics** page counts the books of the library you have chosen: the authors, series, publishers, labels and formats that come up most, and what was paid, with one total per currency. Labels are the library's and your own. A publisher written two ways counts as two.

## Shelves and places

![A place drawn as a bookcase](../assets/screenshots/shelves.png)

The **Shelves** page is where you create places and see what stands on them, in the library you have chosen. A place is a room, a bookcase or a shelf, and places can sit inside one another. It starts on **All places**, with your top-level places as cards. Open one to go inside; the line at the top shows where you are and leads back up, as does your browser's or phone's back button. **New place** adds a place where you are: at the top level, or inside the place on screen. The place you opened is drawn as a bookcase: one board for each place inside it, then the books on the place itself. A place inside that holds places too, such as a bookcase in a room, is drawn as a bookcase of its own, with its shelves as rows. Rows follow the order of the names, numbers counted as numbers ("Shelf 2" before "Shelf 10"). Books stand as spines in the colour of their cover, thicker when they have more pages. Select a book to open it or move it; with a mouse you can also drag it to another board. Books without a place wait below the bookcase.

**Edit place** renames or moves a place, and deletes it. Deleting a place also deletes the places inside it; their books stay in the library, without a place.

BnF and MARC catalogues say who did what, so translators, illustrators and others are listed under their role on a book page. A translator is not counted as an author; an illustrator is listed as both. Searching your books looks at authors, not at the other roles.

The **publisher's price** is a detail of the book, filled by BnF when it knows it. It is separate from the price you paid for your copy, and the statistics count only what you paid.

## Correcting book details

Book details are shared by every library on the server: a change shows everywhere the book is. Instance administrators, and anyone who may edit a library holding the book, can open **Edit catalog details** on a book page to correct the title, authors, contributors (translator, illustrator, colorist, cover artist, preface, editor, or another role you name), series, subtitle, publisher, release date (a year, with the month and day if you know them), language, pages, publisher's price or description (API: `PATCH /v1/editions/{id}`, from a signed-in browser session only; API tokens are refused). Edited fields are locked and never overwritten. The same panel can **refresh from providers** (replaces only fields that were not edited by hand; a book no provider knows, or without ISBN, is not an error: it keeps its data and says so). Administrators can also **exclude a book from provider refreshes** when a provider returns nonsense for it, and `DELETE /v1/editions/{id}` removes an edition no library holds any more. Since anyone who can create a library can add a book to it and then correct it, keep registration closed if you do not trust everyone with an account.

**Automatic and bulk refresh.** Once a week the providers are asked again about books none of them knew (or that were never looked up and carry no provider data), one lookup per second, at most 500 per run, never more than once a week for the same book. Anyone who may edit a library (editors and library administrators) can ask for a refresh of one book (*Refresh metadata* under the book) or of the unknown books of that library (button above the shelf, `POST /v1/libraries/{id}/catalog/refresh`); including books providers already described needs library administration. In *Settings > Administration > Book metadata refresh* instance administrators start a run for the whole server or any library (`POST /v1/admin/catalog/refresh`). Excluding a book from refreshes stays with instance administrators. A book you excluded from refreshes is never touched by any of these, and fields you edited by hand are never overwritten. When all providers are down the run stops and the next one retries.

## Labels

A label is a name and a colour you put on a book, author, series, place or list.

![The labels screen](../assets/screenshots/labels.png)

- On a **book page**, **Edit** under *Labels* puts labels on the book, its authors and its series, and creates new ones. On **Shelves** and **Lists** the same control labels a place or a list.
- The **Library** page filters by label (see *Finding books*). The result includes the books whose author or series carries it; labels on places and lists do not spread to books.
- The **Labels** page renames, recolours and deletes them. The same actions exist in the API (`/v1/labels`).

- A **shared** label belongs to a library: everyone with access sees it. Creating, renaming and deleting one needs write access to the library; putting it on a place needs the permission to manage places, and on a list the permission to manage lists. It only goes on what the library holds.
- A **private** label belongs to you: nobody else sees it, and you can put it on anything you can see.

A label on a book covers all its editions and copies. Merging two authors or series keeps the labels of both. Each library, and each person, can have up to 200 labels, on up to 20,000 things in all. Exports carry labels: a library export the shared ones, your account export your private ones too. On import, a label joins the one of the same name, and a link to something absent from the archive is left out.

## QR labels and inventory

Under **Edit place**, print the place's **QR label**. Scanning it with the phone's camera opens the scanner on that place: the books you scan next go there. **Inventory** compares a list of scanned ISBNs with what the place (and everything below it) should contain.

## Loans

Lend one of your copies from its book menu, or record a book you **borrowed** (from a person or a library) in the Loans page. Every member who may record loans in a library (editors and administrators in the standard profiles, or any profile with `loan.write`) sees all of its loans and can return or reschedule them, not only the person who recorded them. Someone who loses access to a library can no longer see or return its loans. Reminders go out the day before, on the due day, and weekly while overdue.

### Notifications

An **email** channel only starts receiving messages after you enter the 6-digit code mailed to the address (valid 30 minutes, five attempts; ask for a new one if needed). Nobody can make the server send reminders to an address they do not control. Every user is limited per day (`BIBLISANN_EMAIL_DAILY_CAP`, default 20 mails, confirmation codes included).

In **Settings > Account > Notifications** add where you want to be told: email (needs SMTP on the server), a webhook (the request body is signed with the secret shown once, header `X-Biblisann-Signature: sha256=<hmac>`), or an ntfy topic URL. **Send a test** checks them. Targets on private networks are refused for webhooks and ntfy.

On a phone or computer, **Settings > Account > Notifications > Enable notifications on this device** subscribes this browser to push messages (needs the server's VAPID keys; on iPhone, install the app to the home screen first).

A **calendar feed** (Settings > Account > Access tokens > *Create calendar feed*) gives a private URL to subscribe to in any calendar app; it only shows due dates and can be revoked.

## Sharing

Library administrators share a library with a user (by email) or a group, with the role `read`, `edit`, `admin`, or a **custom profile** (a chosen set of permissions). In **Settings > Sharing** (open a library you administer) you share with a user by email or with a group, and define custom profiles from checkboxes of permissions. Instance administrators create the groups and their members in **Settings > Administration > User groups**. Sharing with an address that has no account does nothing visible, so addresses cannot be probed. Instance administrators are asked whether to send an **invitation** instead: a link valid 7 days (emailed when the server has SMTP, shown on screen otherwise) that lets the person create an account, even when registration is closed, and receive the library; they can change their email afterwards. Creating an invitation needs a recent re-authentication. The same actions exist in the API (`/v1/libraries/{id}/sharing`, `/profiles`, `/v1/groups`).

## Tokens, scripts and AI assistants

**Settings > Account > Access tokens** creates personal access tokens (`Authorization: Bearer bb_pat_…`). A token is read-only unless you allow changes, never exceeds your rights, and can be restricted to some libraries through the API. The MCP endpoint `/mcp` accepts the same tokens, so an AI assistant can search your library, check whether you own a book, add a scanned ISBN or lend a book. It has no delete tool, and everything it reads from your library is flagged to the assistant as untrusted text.

## Adding many books, and request limits

In the scan page, **Add a list of ISBNs** takes pasted ISBNs (one per line, or separated by commas or semicolons; ISBN-10 and hyphens are fine), skips books you already own and queues the rest. They are sent one by one through the same offline outbox as scans, so they survive a closed tab, and the page slows down by itself when the server's request limit is near.

Every authenticated API response carries the IETF rate-limit header fields (a draft standard, `draft-ietf-httpapi-ratelimit-headers`): `RateLimit-Policy: "default";q=600;w=60` (the quota and its window in seconds) and `RateLimit: "default";r=12;t=30` (tokens left and seconds until full). Over the limit the answer is `429` with `Retry-After`. Scripts should read these headers and pace themselves.

## Import and backup

**Settings > Data > Import from another service** loads a **Goodreads**, **StoryGraph** or **LibraryThing** export (CSV; LibraryThing's tab-separated export works too): books you read or own get a copy, "to-read" books go to the wishlist, star ratings become grades (five stars is 10), reviews become comments. No metadata provider is queried; re-importing does not duplicate copies.

Backups: `biblisann backup > backup.tar` and `biblisann restore < backup.tar` (into an empty instance) use a versioned logical format, covers and authentication factors included; administrators can also download one in Settings > Administration. Set the original `BIBLISANN_SECRET_KEY` when restoring a backup containing TOTP factors. Restore refuses an incorrect or missing key. Legacy version 1 archives omitted authentication factors and are refused to prevent silently disabling MFA; use a database-level backup or make a new logical backup from the original instance. The archive holds password hashes and authentication data: store it like the database. Database-level disaster recovery (`pg_dump`, CloudNativePG/barman) is separate and recommended too.

An import may take up to five minutes; past that it stops. Running a CSV import again carries on without duplicating anything.

Imports commit their database changes together. Covers are stored afterward on a best-effort basis;
an unavailable cover store can leave an imported edition without its cover.

## Cover storage

Covers currently make up the file data. Locally, they live under `BIBLISANN_FILE_DATA_DIR/covers/`, in hash-based subdirectories. In S3 they live under `covers/` beneath `BIBLISANN_S3_PREFIX` (or `covers/` at the bucket root if the prefix is empty). Previous flat S3 keys are not read or migrated; this layout requires a fresh store. PostgreSQL holds the database separately. To migrate file data between backends, configure both stores, stop cover writes, then run `biblisann migrate-file-data local s3` or `biblisann migrate-file-data s3 local`. The former `migrate-covers` command is no longer available. The command copies supported files; it does not switch the backend or delete the source. After a successful copy, change `BIBLISANN_STORAGE_BACKEND`, restart and verify the app, and retain the source until satisfied. Unknown files or objects make the command fail rather than silently omit data; use a dedicated S3 prefix. Use S3 for several replicas.

**Missing cover files.** A weekly job compares cover records in PostgreSQL with the stored files. It tries to rebuild missing thumbnails from intact full-size images and to retrieve missing full-size images from eligible metadata providers. A downloaded image is restored only if its processed content matches the original hash. Provider changes, missing ISBNs, disabled providers and custom uploads can prevent recovery. Covers created in the last hour are skipped because imports write files after the database commit. Remaining missing files are reported in the logs and the Prometheus gauges `biblisann_cover_files_missing{kind="full|thumb"}`, `biblisann_cover_check_editions_affected` and `biblisann_cover_check_last_run_timestamp_seconds` (for multiple replicas, use `max()`). Administrators can start the job from Settings. `biblisann covers-check` performs a report-only check, prints counts and exits with status 1 if files are missing; it does not update those gauges. Restore unrecoverable files from backup or attach a replacement cover. Back up PostgreSQL and file data; this job is not a backup.

**Background jobs.** Instance administrators can start scheduled tasks from Settings, including maintenance, reminder scans, metadata refresh and file checks. Integrations that are not configured are unavailable. The screen also lists up to 50 discarded notification jobs for retry; a retry can duplicate delivery to channels that succeeded during an earlier partially failed attempt. Runs are asynchronous and a queued response does not mean the work has completed; check server logs for results.

## Take your data with you, and leave

- **Export**: *Settings > Data > Download all my data* gives one `.tar` with your profile, contacts, lists, reading status, grades, private labels and every library you administer (copies, places, loans, covers, attached files). A single library: `GET /v1/libraries/{id}/export`. Libraries shared with you belong to their owners and are not included. The file contains no passwords or tokens.
- **Import**: *Restore from an account export* or *Import a library export* creates new libraries and lists; it never overwrites anything, never changes your email or sign-in, and works on another server.
- **Attached files in archives**: an archive can be large. An import reads at most 64 MiB plus one library's allowance of files (`BIBLISANN_FILE_LIBRARY_MB`, 2 GiB by default or when unbounded), for an account export too: if yours holds more, import its libraries one by one. Files this server does not accept (too large, a type it does not allow, or files turned off) are left out and counted in the result. A reverse proxy in front of Biblisann must allow request bodies that large.
- **Sign-in sessions**: *Where I am signed in* lists your browsers; revoke one, or sign out everywhere else. *Authorized applications* lists the MCP clients you approved; revoke any of them.
- **Delete my account**: removes the account and the libraries only you use. If you alone administer a library that others use, choose a successor first (or tick the option to promote another member). Administrators can disable, sign out or delete accounts in *Settings > Administration > Accounts*.

## Community ratings

With a Hardcover token configured, the server fetches Hardcover's rating for every book with an ISBN in the background (about 50 requests a minute at most, retried when Hardcover is busy or down) and refreshes them every few days. They appear next to your own grade and never replace it.

## Hardcover (two-way)

*Settings > Data > Hardcover*: paste your Hardcover API token and choose the direction: **both ways**, **Hardcover to Biblisann only**, or **Biblisann to Hardcover only**. Reading status and your rating are kept in step, books are matched by ISBN, and when both sides changed a book the most recent edit wins. A large library syncs a bit at a time in the background (Hardcover allows about 60 requests a minute). *Unlink* forgets the token and leaves your data untouched on both sides. If Hardcover rejects the token, the screen asks you to link again.
