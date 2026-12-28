# Configuration

Every setting is an environment variable named `BIBLISANN_<NAME>`. Sensitive settings also accept `BIBLISANN_<NAME>_FILE`, containing the path of a file that holds the value (Docker/Kubernetes secrets).

An optional file in `KEY=value` form can be selected with `BIBLISANN_CONFIG_FILE` in the environment. Use full variable names, one per line. Blank lines and lines beginning with `#` are ignored; inline comments are part of the value. Matching surrounding single or double quotes are removed; shell expansion is not performed. Duplicate keys fail. A setting may appear only once across the environment and config file, including its `_FILE` form. Secret files are limited to 1 MiB and trailing line endings are removed.

Boolean settings accept `true` or `false` (also `1`, `0`, `t`, `f` and their uppercase forms). Integer settings accept decimal integers from 1 to 65535. Durations are positive Go durations such as `30s` or `2m`. Comma-separated lists are trimmed and lowercased. An explicitly empty value is different from an unset value and may fail validation. `BIBLISANN_VERSION` in the Compose example selects the container image tag; it is not an application setting.

!!! warning "One source per value"
    Giving the same value twice (variable and `_FILE`, or environment and config file) stops the server at startup with an error that names the setting. Error messages never print values.

[`biblisann.env.example`](biblisann.env.example) lists every setting, commented out, ready to copy. Secrets are listed with both forms below.

## All settings

In the tables, a second name ending in `_FILE` means the setting is secret and can be read from a file. No other setting has a `_FILE` form.

### Server

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_DATABASE_URL`<br>`BIBLISANN_DATABASE_URL_FILE` | none, required | PostgreSQL connection string; see [PostgreSQL connection](#postgresql-connection). |
| `BIBLISANN_BASE_URL` | `http://localhost:8080` | Public address of the server: an `http` or `https` origin with optional port, without credentials, path, query or fragment. `https` enables HSTS. |
| `BIBLISANN_LISTEN_ADDR` | `:8080` | TCP listen address in `host:port` form, for example `127.0.0.1:8080`. |
| `BIBLISANN_TRUSTED_PROXIES` | empty | Comma-separated CIDRs or IPs of reverse proxies allowed to set `X-Forwarded-For`. Empty: the header is ignored. |
| `BIBLISANN_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `BIBLISANN_LOG_FORMAT` | `json` | `json` or `text`. |
| `BIBLISANN_SHUTDOWN_TIMEOUT` | `20s` | Time allowed to finish requests in flight on SIGTERM. |
| `BIBLISANN_MIGRATE_ON_START` | `true` | Apply database migrations at start. |
| `BIBLISANN_FILE_DATA_DIR` | `data` (`/data` in the image) | Directory for local files, separate from the database. With `local` storage, covers are kept in its `covers` subdirectory. Must be writable and persistent. A relative path starts at the working directory. |
| `BIBLISANN_SOURCE_URL` | `https://github.com/larueli/biblisann` | Address of the source of the running version, shown in the footer and in `/v1/about` (AGPL section 13). For GitHub addresses, release builds append `/tree/v<version>`. Operators of modified versions point it at their source. |
| `BIBLISANN_CONFIG_FILE` | none | Path of an optional settings file (see the top of this page). Read from the environment only. |

### Accounts and sign-in

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_REGISTRATION` | `first-user` | `first-user`: only the first account may register, and it becomes the administrator. `open`: anyone. `closed`: nobody (administrators create accounts). |
| `BIBLISANN_SECRET_KEY`<br>`BIBLISANN_SECRET_KEY_FILE` | none | Base64 of 32 random bytes (`openssl rand -base64 32`). Seals authenticator secrets; without it two-factor is off. Losing it disables enrolled authenticators. |
| `BIBLISANN_PASSKEYS` | `true` | `false` turns passkey sign-in off. Passkeys need `BIBLISANN_BASE_URL` to be the real `https` address (or localhost). |

### Single sign-on (OIDC)

Off unless the issuer is set; the client ID and secret are then required. Register `<BASE_URL>/v1/auth/oidc/callback` as the redirect URI. See [single sign-on](oidc.md).

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_OIDC_ISSUER` | none | Issuer address of the provider. |
| `BIBLISANN_OIDC_CLIENT_ID` | none | Client ID. |
| `BIBLISANN_OIDC_CLIENT_SECRET`<br>`BIBLISANN_OIDC_CLIENT_SECRET_FILE` | none | Client secret. |
| `BIBLISANN_OIDC_SCOPES` | `openid,email,profile,groups` | Comma-separated scopes. |
| `BIBLISANN_OIDC_GROUPS_CLAIM` | `groups` | Claim holding the user's groups. |
| `BIBLISANN_OIDC_ADMIN_GROUP` | none | Members of this group are administrators. |
| `BIBLISANN_OIDC_AUTO_CREATE` | `true` | Create an account at the first sign-in. |
| `BIBLISANN_OIDC_LABEL` | none | Text of the sign-in button. |

### Book data

Each lookup sends an ISBN to the providers in use: disable those you do not want to tell.

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_PROVIDERS` | `bnf,openlibrary` | Comma-separated, in priority order: `bnf`, `openlibrary`, `google`, `loc`, `k10plus`, `static`, or an addon's name. Libraries, users and single requests can change the list. |
| `BIBLISANN_DISABLED_PROVIDERS` | empty | Providers disabled for everyone. |
| `BIBLISANN_GOOGLE_BOOKS_KEY`<br>`BIBLISANN_GOOGLE_BOOKS_KEY_FILE` | none | Optional Google Books API key, for the `google` provider. |
| `BIBLISANN_STATIC_PROVIDER_FILE` | none | JSON file `{"<isbn13>": {"title": "...", "authors": [...]}}` served by the `static` provider, with no network. |
| `BIBLISANN_ADDON_PROVIDERS_FILE` | none | JSON list `[{"name":"mine","url":"https://...","token":"..."}]` of [addon providers](../dev/addons.md). This is always a path; protect the file, as it holds tokens. |
| `BIBLISANN_HARDCOVER_TOKEN`<br>`BIBLISANN_HARDCOVER_TOKEN_FILE` | none | Enables community ratings from Hardcover, fetched in the background. |
| `BIBLISANN_HARDCOVER_REFRESH_DAYS` | `3` | Days before a rated book is checked again. |
| `BIBLISANN_HARDCOVER_PER_MINUTE` | `50` | Request budget per minute (Hardcover allows 60). |

### Cover storage

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_STORAGE_BACKEND` | `local` | `local` or `s3`. PostgreSQL is the database either way. |
| `BIBLISANN_S3_ENDPOINT` | none | `host:port`, without a scheme. Required with `s3`. |
| `BIBLISANN_S3_BUCKET` | none | An existing bucket. Required with `s3`. |
| `BIBLISANN_S3_REGION` | none | Region. |
| `BIBLISANN_S3_ACCESS_KEY` | none | Access key ID. Required with `s3`. |
| `BIBLISANN_S3_SECRET_KEY`<br>`BIBLISANN_S3_SECRET_KEY_FILE` | none | Secret key. Required with `s3`. |
| `BIBLISANN_S3_PREFIX` | none | Object key prefix. Covers go under `covers/` below it. |
| `BIBLISANN_S3_USE_SSL` | `true` | Use HTTPS (`false`: HTTP). |

### Files of copies and places

Members of a library can see them; adding and removing needs the right to edit. Pictures are encoded again by the server; every other file is only ever downloaded. They are stored beside the covers and included in `biblisann backup`.

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_FILE_MAX_MB` | `50` | Largest file accepted, in MB, up to 1024. A file is held in memory while it is received. `0` turns adding files off. |
| `BIBLISANN_FILE_LIBRARY_MB` | `2048` | Total per library, in MB. `0`: no limit. |
| `BIBLISANN_FILE_TYPES` | none | Extensions allowed, separated by commas, such as `jpg,pdf,txt`. Pictures are named `.jpg`. None: any file. |

### Email

Off unless the host is set.

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_SMTP_HOST` | none | Mail server. |
| `BIBLISANN_SMTP_PORT` | `587` | Port. |
| `BIBLISANN_SMTP_MODE` | `starttls` | `starttls`, `tls`, or `none` (trusted local relay only). |
| `BIBLISANN_SMTP_USERNAME` | none | User name, when the server asks for one. |
| `BIBLISANN_SMTP_PASSWORD`<br>`BIBLISANN_SMTP_PASSWORD_FILE` | none | Password, only sent over TLS. |
| `BIBLISANN_SMTP_FROM` | none | Sender address. Required with a host. |
| `BIBLISANN_EMAIL_DAILY_CAP` | `20` | Most mails one user can trigger per day (notifications and confirmation codes). |

### Web Push

Generate the keys with `biblisann vapid`. Set both keys or neither.

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_VAPID_PUBLIC_KEY` | none | Public key. |
| `BIBLISANN_VAPID_PRIVATE_KEY`<br>`BIBLISANN_VAPID_PRIVATE_KEY_FILE` | none | Private key. |
| `BIBLISANN_VAPID_SUBJECT` | the base URL | Contact address given to push services. |

### Language model

Off unless a provider is set. See [security](security.md) for what is sent.

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_LLM_PROVIDER` | none | `openai` (the chat completions format: OpenAI, LiteLLM, Ollama and other compatible servers) or `anthropic`. Each user must also agree on the **Discover** screen before their reading is sent. |
| `BIBLISANN_LLM_MODEL` | none | Model name, as the server knows it. Required with a provider. |
| `BIBLISANN_LLM_VISION_MODEL` | none | A model that accepts images, on the same provider. Set, books can be added from a photo of a shelf. |
| `BIBLISANN_LLM_URL` | the provider's public API | API root (`https://api.openai.com/v1` or `https://api.anthropic.com/v1`). This one address may be on a private network or localhost; link-local and cloud metadata addresses stay blocked. With `http` the key and data travel in clear text. |
| `BIBLISANN_LLM_API_KEY`<br>`BIBLISANN_LLM_API_KEY_FILE` | none | API key. Required with `anthropic`; optional for a local server. |
| `BIBLISANN_SHOP_URL` | none | Link to a shop for proposed books, with `{isbn}` or `{query}`, for example `https://shop.example.org/search?q={isbn}`. With `{isbn}`, books without one get no link. |

### Limits, scaling and monitoring

| Variable | Default | Description |
|---|---|---|
| `BIBLISANN_API_RATE_LIMIT` | `600` | Requests per user and minute, 1 to 65535; it cannot be turned off. Calls that reach external providers weigh 5, refreshes 10, imports 20. MCP calls count like API calls, OPDS is metered per client address, covers and other anonymous routes are not metered. |
| `BIBLISANN_VALKEY_URL`<br>`BIBLISANN_VALKEY_URL_FILE` | none | `redis://` or `rediss://` address; shares rate limits between replicas. |
| `BIBLISANN_GC_SOFT_DELETE_DAYS` | `90` | Days a deleted copy can be restored before the daily cleanup purges it. |
| `BIBLISANN_METRICS_TOKEN`<br>`BIBLISANN_METRICS_TOKEN_FILE` | none | Enables `/metrics` (Prometheus), protected by `Authorization: Bearer <token>`. |
| `BIBLISANN_METRICS_PUBLIC` | `false` | `true` enables `/metrics` **without** authentication: only behind something that protects it. |

### Tracing

| Variable | Default | Description |
|---|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT`<br>`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | none | Absolute OTLP/HTTP collector address. Either one enables tracing; the trace-specific one wins. The exporter also reads the other standard OpenTelemetry settings; see the [OTLP exporter specification](https://opentelemetry.io/docs/specs/otel/protocol/exporter/). These have no `_FILE` form and are not read from the settings file. |

## Giving settings to a deployment

- **Binary:** environment variables, or a file named by `BIBLISANN_CONFIG_FILE`.
- **Compose:** the [example](install.md) reads `.env`. It already sets `BIBLISANN_DATABASE_URL_FILE` and `BIBLISANN_SECRET_KEY_FILE`; do not also set the plain form of either. For another `_FILE` setting, add the secret under `secrets:` in the Compose file so that the file exists in the container.
- **Helm:** the chart's values cover the common settings. Pass the others through `extraEnv` or `extraEnvFrom`, taking secrets from a Kubernetes Secret.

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
