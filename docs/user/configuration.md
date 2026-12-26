# Configuration

Every setting is an environment variable named `BIBLISANN_<NAME>`. Sensitive settings also accept `BIBLISANN_<NAME>_FILE`, containing the path of a file that holds the value (Docker/Kubernetes secrets).

An optional file in `KEY=value` form can be selected with `BIBLISANN_CONFIG_FILE` in the environment. Use full variable names, one per line. Blank lines and lines beginning with `#` are ignored; inline comments are part of the value. Matching surrounding single or double quotes are removed; shell expansion is not performed. Duplicate keys fail. A setting may appear only once across the environment and config file, including its `_FILE` form. Secret files are limited to 1 MiB and trailing line endings are removed.

Boolean settings accept `true` or `false` (also `1`, `0`, `t`, `f` and their uppercase forms). Integer settings accept decimal integers from 1 to 65535. Durations are positive Go durations such as `30s` or `2m`. Comma-separated lists are trimmed and lowercased. An explicitly empty value is different from an unset value and may fail validation. `BIBLISANN_VERSION` in the Compose example selects the container image tag; it is not an application setting.

!!! warning "One source per value"
    Giving the same value twice (variable and `_FILE`, or environment and config file) stops the server at startup with an error that names the setting. Error messages never print values.

A commented starting point is in `deploy/compose/.env.example`.

| Variable | Default | Sensitive | Description |
|----------|---------|-----------|-------------|
| `BIBLISANN_DATABASE_URL` | none, required | yes (`_FILE`) | PostgreSQL connection string; see [PostgreSQL connection](#postgresql-connection). |
| `BIBLISANN_BASE_URL` | `http://localhost:8080` | no | Absolute `http` or `https` origin with optional port, without credentials, path, query or fragment. `https` enables HSTS. |
| `BIBLISANN_LISTEN_ADDR` | `:8080` | no | TCP listen address in `host:port` form, for example `:8080` or `127.0.0.1:8080`. |
| `BIBLISANN_TRUSTED_PROXIES` | empty | no | Comma-separated CIDRs or IPs of reverse proxies allowed to set `X-Forwarded-For`. Empty: the header is ignored. |
| `BIBLISANN_LOG_LEVEL` | `info` | no | `debug`, `info`, `warn`, `error`. |
| `BIBLISANN_LOG_FORMAT` | `json` | no | `json` or `text`. |
| `BIBLISANN_SHUTDOWN_TIMEOUT` | `20s` | no | Positive duration allowed to finish in-flight requests on SIGTERM, for example `30s`. |
| `BIBLISANN_MIGRATE_ON_START` | `true` | no | Apply database migrations at start. |
| `BIBLISANN_REGISTRATION` | `first-user` | no | `first-user`: only the very first account may register (it becomes the administrator). `open`: anyone. `closed`: nobody (administrators create accounts). |
| `BIBLISANN_FILE_DATA_DIR` | `data` (`/data` in the image) | no | Root directory for persistent local file data, distinct from the PostgreSQL database. With `BIBLISANN_STORAGE_BACKEND=local`, covers and thumbnails are stored in its `covers` subdirectory. Use a writable, persistent directory or volume. Relative paths are resolved from the process working directory. |
| `BIBLISANN_PROVIDERS` | `bnf,openlibrary` | no | Comma-separated provider names in priority order: `bnf`, `openlibrary`, `google`, `loc`, `k10plus`, `static`, or a configured addon name. Libraries, users and single requests can override the list. |
| `BIBLISANN_DISABLED_PROVIDERS` | empty | no | Comma-separated provider names disabled for everyone. Each lookup sends an ISBN to the provider: disable providers you do not want to leak to. |
| `BIBLISANN_STATIC_PROVIDER_FILE` | none | no | JSON file `{"<isbn13>": {"title": "...", "authors": [...]}}` served by the `static` provider (add `static` to `BIBLISANN_PROVIDERS`). No network. |
| `BIBLISANN_STORAGE_BACKEND` | `local` | no | File storage: `local` (currently covers under `BIBLISANN_FILE_DATA_DIR/covers`) or `s3`. PostgreSQL remains the database in either case. |
| `BIBLISANN_S3_ENDPOINT`, `_BUCKET`, `_REGION`, `_ACCESS_KEY`, `_PREFIX` | none | no | S3 endpoint (`host:port`, no scheme), existing bucket name, region, access-key ID and optional object-key prefix. Endpoint, bucket and access key are required with the `s3` backend. Covers use `covers/` under the configured prefix. |
| `BIBLISANN_S3_SECRET_KEY` | none | yes (`_FILE`) | S3 secret key, required with the `s3` backend. `BIBLISANN_S3_USE_SSL` is a boolean (default `true`): use HTTPS when true, HTTP when false. |
| `BIBLISANN_SMTP_HOST`, `_PORT` (587), `_USERNAME`, `_FROM`, `_MODE` | none | no | Outgoing email: hostname, numeric port, optional authentication username, and sender email address. `_FROM` is required with a host. `_MODE`: `starttls` (default), `tls`, `none` (trusted local relay only). |
| `BIBLISANN_SMTP_PASSWORD` | none | yes (`_FILE`) | SMTP password; only sent over TLS. |
| `BIBLISANN_VAPID_PUBLIC_KEY`, `BIBLISANN_VAPID_PRIVATE_KEY` | none | private key: yes (`_FILE`) | Web Push keys; generate with `biblisann vapid`. Set both or none. `BIBLISANN_VAPID_SUBJECT` is the contact URL (defaults to the base URL). |
| `BIBLISANN_SECRET_KEY` | none | yes (`_FILE`) | Base64 of 32 random bytes (`openssl rand -base64 32`). Seals authenticator secrets; without it two-factor is off. Losing it disables enrolled authenticators. |
| `BIBLISANN_PASSKEYS` | `true` | no | `false` turns passkey sign-in off. Passkeys need `BIBLISANN_BASE_URL` to be the real https address (or localhost). |
| `BIBLISANN_OIDC_ISSUER`, `_CLIENT_ID`, `_SCOPES`, `_GROUPS_CLAIM` (`groups`), `_ADMIN_GROUP`, `_AUTO_CREATE` (`true`), `_LABEL` | none | no | Single sign-on: issuer URL, client ID, comma-separated scopes (default `openid,email,profile,groups` when empty), group claim name, administrator group, auto-create boolean and display label. Set client ID and secret with the issuer. Redirect URI to register at the provider: `<BASE_URL>/v1/auth/oidc/callback`. |
| `BIBLISANN_EMAIL_DAILY_CAP` | `20` | no | Most mails one user can trigger per day (notifications and email confirmation codes). Extra mails are skipped until tomorrow. |
| `BIBLISANN_API_RATE_LIMIT` | `600` | no | Request quota per user and minute (1–65535; the current parser rejects `0`). Calls that reach external providers weigh 5, refreshes 10, imports 20; MCP calls count like API calls (adding a book through MCP weighs 5) and OPDS feeds are metered per client address; cover images and other anonymous routes are not metered. Shared by all replicas when `BIBLISANN_VALKEY_URL` is set. |
| `BIBLISANN_OIDC_CLIENT_SECRET` | none | yes (`_FILE`) | OIDC client secret. |
| `BIBLISANN_GOOGLE_BOOKS_KEY` | none | yes (`_FILE`) | Optional Google Books API key (add `google` to `BIBLISANN_PROVIDERS` to use the provider). Other providers: `loc`, `k10plus`. |
| `BIBLISANN_ADDON_PROVIDERS_FILE` | none | no (the file holds tokens) | JSON list `[{"name":"mine","url":"https://...","token":"..."}]` of addon providers. |
| `BIBLISANN_HARDCOVER_TOKEN` | none | yes (`_FILE`) | Enables community ratings from Hardcover for every book with an ISBN, refreshed in the background. |
| `BIBLISANN_HARDCOVER_REFRESH_DAYS`, `_PER_MINUTE` | `3`, `50` | no | Positive integer days before rechecking a rated book, and positive integer request budget per minute, respectively (Hardcover allows 60). |
| `BIBLISANN_VALKEY_URL` | none | yes (`_FILE`) | `redis://` or `rediss://` URL; shares rate limits between replicas. |
| `BIBLISANN_METRICS_TOKEN` | none | yes (`_FILE`) | Enables `/metrics` (Prometheus) protected by `Authorization: Bearer <token>`. |
| `BIBLISANN_METRICS_PUBLIC` | `false` | no | `true` enables `/metrics` **without** authentication: only behind a reverse proxy or network policy that protects it. Without a token and without this flag the route does not exist. |
| `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | none | no | Absolute OTLP/HTTP collector URL. Either nonempty setting enables tracing; when both are empty, tracing is off. The trace-specific endpoint takes precedence. The exporter also reads standard OpenTelemetry exporter settings; see the [OTLP exporter specification](https://opentelemetry.io/docs/specs/otel/protocol/exporter/). |
| `BIBLISANN_LLM_PROVIDER` | none | no | `openai` (the chat completions format: OpenAI, LiteLLM, Ollama and other compatible servers) or `anthropic`. Unset, no language model is used. Each user must also agree on the **Discover** screen before their reading is sent. |
| `BIBLISANN_LLM_MODEL` | none | with a provider | Model name, as the server knows it. |
| `BIBLISANN_LLM_VISION_MODEL` | none | no | A model that accepts images, on the same provider and address. Set, books can be added from a photo of a shelf; it may be the same as `BIBLISANN_LLM_MODEL`. |
| `BIBLISANN_LLM_URL` | `https://api.openai.com/v1` or `https://api.anthropic.com/v1` | no | API root. This one address may be on a private network or localhost (a self-hosted model); link-local and cloud metadata addresses stay blocked. Use `https` unless the server is local: with `http` the key and the data travel in clear text. |
| `BIBLISANN_LLM_API_KEY` (or `_FILE`) | none | with `anthropic` | API key; optional for a local server. |
| `BIBLISANN_SHOP_URL` | none | no | Link to a shop for proposed books, with `{isbn}` or `{query}`, for example `https://shop.example.org/search?q={isbn}`. With `{isbn}`, books without one get no link. |
| `BIBLISANN_SOURCE_URL` | `https://github.com/larueli/biblisann` | no | Absolute HTTP(S) URL without credentials pointing to the source of the running version. Exposed in `/v1/about` and shown in the footer (AGPL section 13). For GitHub URLs, release builds append `/tree/v<version>`; other URLs are used as configured. Operators of modified versions should point to the matching source. |
| `BIBLISANN_GC_SOFT_DELETE_DAYS` | `90` | no | Positive integer days during which a deleted copy can be restored before the daily cleanup purges it. |
| `BIBLISANN_CONFIG_FILE` | none | no | Path of an optional config file. |

## PostgreSQL connection

Set `BIBLISANN_DATABASE_URL` to a PostgreSQL connection URI, or set
`BIBLISANN_DATABASE_URL_FILE` to the path of a file containing it. The file must be readable by
the application process; in a container, mount it inside the container. Set only one form, not
both. Treat the entire URI as a secret: it normally contains a database password.

The URI format is:

```text
postgresql://USER:PASSWORD@HOST:5432/DATABASE?sslmode=verify-full&sslrootcert=/path/to/ca.pem&pool_max_conns=10
```

Replace each placeholder. `postgres://` is also accepted. `HOST` is resolved from the app's
environment: in the supplied Compose example, the database service is named `db`; `localhost`
inside the app container refers to that container. The port defaults to 5432. Percent-encode
reserved characters in URI components, including passwords (for example, `@` as `%40`, `:` as
`%3A`, `/` as `%2F`, and `%` as `%25`). Avoid committing the URI or putting a real password in
shell history. The [installation guide](install.md) shows how to create the Compose secret file.

Common URI query options include:

| Option | Meaning |
|--------|---------|
| `sslmode` | `verify-full` verifies the server certificate and host name; use it for a TLS-enabled remote database. `verify-ca` verifies the certificate chain only. `require` requires TLS without host-name verification. `disable` disables TLS and is appropriate only for a trusted network. If omitted, pgx defaults to `prefer`, which can fall back to an unencrypted connection. |
| `sslrootcert` | Path to a PEM CA certificate available to the app, or `system` for the system trust store. With a private CA, mount the file into the container and use its container path. |
| `sslcert`, `sslkey` | Paths to a client certificate and private key when the server requires mutual TLS; mount them securely into the app container. |
| `connect_timeout` | Connection timeout in seconds, for example `connect_timeout=10`. Biblisann also limits its initial database ping to 10 seconds. |
| `application_name` | Name shown to the PostgreSQL server for these connections. |
| `pool_max_conns` | Maximum connections per Biblisann process; default is the larger of 4 or the number of CPUs. Set at least 3 for background-job locking. |
| `pool_min_conns`, `pool_min_idle_conns` | Minimum total and idle connections, respectively; both default to 0. Size these within the server's connection budget across all replicas. |
| `pool_max_conn_lifetime_jitter`, `pool_ping_timeout` | pgx pool durations such as `30s`; both default to `0`. |

The driver also parses `pool_max_conn_lifetime`, `pool_max_conn_idle_time`, and
`pool_health_check_period`, but Biblisann currently **overrides** them to `1h`, `10m`, and `1m`
respectively after parsing. Setting them in the URI does not change those values. pgx accepts
keyword/value connection strings as well; see the [pgx pool reference](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#ParseConfig)
and [PostgreSQL URI reference](https://www.postgresql.org/docs/current/libpq-connect.html#LIBPQ-CONNSTRING)
for further supported connection settings. PostgreSQL 18 or newer is required.

## File data

The data directory is the application's persistent local file storage. Library data, accounts,
jobs and settings are stored in PostgreSQL. Imports also need a writable temporary directory
(`TMPDIR` or the operating system default); those temporary files are not the cover store and may
be removed after an import completes. With S3 storage, covers are kept in the configured bucket.

The PostgreSQL connection pool needs at least three connections so background-job locks leave
capacity for application work. If you override pgx pool settings in the database URL, set
`pool_max_conns` to at least 3; startup rejects smaller values.

`BIBLISANN_DATA_DIR` and `BIBLISANN_COVERS_DIR` are rejected. Set `BIBLISANN_FILE_DATA_DIR` to the
parent directory containing `covers`. If you used `BIBLISANN_COVERS_DIR` for the covers directory
itself, move that directory into the new file-data directory as `covers`. Renaming the variable does
not move files.

## Endpoints for operators

| Path | Purpose |
|------|---------|
| `/livez`, `/healthz` | Liveness: the process answers (Docker `HEALTHCHECK`, Kubernetes liveness). |
| `/startupz` | Startup: the server finished starting (Kubernetes startup probe). |
| `/readyz` | Readiness: the database answers (Kubernetes readiness, load balancers). |
| `/health` | The same checks as JSON, with versions and latency (humans, dashboards). `503` when degraded. |
| `/metrics` | Prometheus metrics, only when enabled (see `BIBLISANN_METRICS_*`). |
| `/docs/` | Interactive API documentation (Swagger UI, Redoc, Stoplight Elements, Scalar), self-hosted. |
| `/openapi.json`, `/openapi.yaml`, `/openapi-3.0.json`, `/openapi-3.0.yaml` | The API description in OpenAPI 3.1 and 3.0. |
| `/v1/about` | Version, license and source URL. |
| `/v1/version` | Running version. |
| `/mcp` | MCP endpoint (bearer token or OAuth). |
| `/.well-known/oauth-protected-resource/mcp`, `/.well-known/oauth-authorization-server` | OAuth discovery for MCP clients. |
| `/scim/v2/` | SCIM 2.0 provisioning (token created by an administrator). |
| `/opds/<feed token>/` | OPDS catalog. |
| `/openapi.json`, `/openapi.yaml` | API description (no authentication). |

## Kubernetes note

Kubernetes injects `<SERVICE>_*` variables for every Service in the namespace. A Service named `biblisann` produces `BIBLISANN_PORT=tcp://...`. Unknown `BIBLISANN_*` variables are ignored, and the Helm chart sets `enableServiceLinks: false`.
