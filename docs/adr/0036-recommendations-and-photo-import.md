# 0036. Reading recommendations, language models and shelf photos

Date: 2026-12-26
Status: Accepted

## Context

The owner wants suggestions of what to read next, from the libraries and from books not yet owned, computed both by fixed rules and, optionally, by a language model (OpenAI, Anthropic, LiteLLM and the like). Shelves should also be importable from a photo.

## Decision

### Rules, always available

Candidates are unread books of the libraries the user can read. Each gets points and a stated reason, so the screen says why: the next volume of a series the user is reading or finished; an author they grade highly; a shared label with books they grade highly; on the wishlist or a list; on the shelf for a long time. Abandoned and already read books are left out. The same data gives the same order. No outbound call.

### Books not owned yet

Three sources, all shown apart from owned books, with "Add to wishlist" and a shop link:

1. Missing volumes of series the user reads (already computed).
2. Other works by authors they grade highly, from the metadata providers already used.
3. Titles proposed by the language model.

A proposal is shown only after a metadata provider confirms a book with that title and author exists and gives its ISBN. Unconfirmed titles are dropped. Missing volumes (source 1) need no confirmation and have no ISBN: a later volume on the shelf proves they exist, and catalogues do not reliably find a volume by its number. The server never buys anything or reads prices; the shop link is an operator-set URL template containing `{isbn}` or `{query}`, off when unset.

### Language model, off by default

Two adapters on `net/http`, no new dependency: the OpenAI chat completions format (OpenAI, LiteLLM, Ollama and other compatible servers) and the Anthropic Messages format. Configured only by the operator: `BIBLISANN_LLM_PROVIDER`, `_URL`, `_MODEL`, `_API_KEY` (or `_API_KEY_FILE`), `_VISION_MODEL`.

- Each user opts in. The screen names the host and lists what is sent: titles, authors, series, grades and reading status. Never names, email addresses, notes, loans or places.
- The configured host, and only it, may be on a private network, because a self-hosted model usually is. Every other outbound call keeps the current rules.
- The model gets no tools. Its answer is parsed as data against a fixed shape and can only rank or name books; it can never write.
- A daily limit per user bounds cost. Results are kept until the user asks again.

### Shelf photos

Two steps. First, adding a book by title and author (API and MCP), flagged "to check": an assistant with vision can then fill a library from photos with no model configured in Biblisann. Second, in the app, when a vision model is configured: take a photo, review the list of spines read, correct it, then add. Nothing is added without that review. The photo is re-encoded, sent once to the model and not kept.

### Bookcase view

A place of kind bookcase shows its shelves as rows, spines side by side. Columns and books lying flat need new position data; they are left out until asked for.

## Alternatives

- Only a language model, as some media request tools do: needs an outside service and can invent books.
- A catalogue of embeddings and a recommendation engine: another service and much memory for a personal library.
- Shop APIs with prices: keys, terms of use and tracking, for little more than a link.

## Consequences

- Data leaves the server when a user opts in. This is stated in the screen and the security documentation.
- Model and vision cost is the operator's.
