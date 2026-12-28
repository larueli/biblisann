# Install

Biblisann is one static binary that embeds the web app. The only required service is PostgreSQL (18 or newer; the Compose files ship 19).

Set `BIBLISANN_BASE_URL` to the public address users type in their browser (scheme and host, no path). Passkeys, OAuth and cookies depend on it.

## Docker Compose

```bash
git clone https://github.com/larueli/biblisann && cd biblisann
# make dev creates random secrets on first run; to do it by hand, see deploy/compose/secrets/README.md
cd deploy/compose/secrets
openssl rand -hex 24 | tr -d '\n' > db_password
printf 'postgres://biblisann:%s@db:5432/biblisann?sslmode=disable' "$(cat db_password)" > database_url
cd ../../..
make dev
```

Then open <http://localhost:8080>. The compose file publishes the port on the loopback interface only: put a reverse proxy with TLS in front, and set `BIBLISANN_BASE_URL` and `BIBLISANN_TRUSTED_PROXIES` accordingly.

## Container image

```bash
docker run --rm \
  --read-only --cap-drop ALL \
  --tmpfs /tmp:rw,nosuid,nodev,noexec,size=256m \
  -e BIBLISANN_BASE_URL=https://books.example.org \
  -e BIBLISANN_DATABASE_URL_FILE=/run/secrets/database_url \
  -v ./database_url:/run/secrets/database_url:ro \
  -v biblisann-data:/data \
  -p 127.0.0.1:8080:8080 \
  ghcr.io/larueli/biblisann:<version>
```

On a fresh instance the first person to register becomes an administrator. Keep the service
accessible only to the operator until that account is created; then expose it through a TLS reverse
proxy with the desired registration policy.

With local storage, the image defaults to `/data` for file data and stores covers under `/data/covers`. Override it with `BIBLISANN_FILE_DATA_DIR`. The named volume keeps
original covers and thumbnails across container removal; library records live in PostgreSQL, which
needs its own persistent storage and backup. Mount an existing writable directory instead if
preferred, and ensure it is writable by UID 65532. `/tmp` is temporary workspace for imports and
does not replace the data volume. For S3 storage, configure `BIBLISANN_STORAGE_BACKEND=s3` and the
S3 settings in [Configuration](configuration.md).

The publishing workflow is intended to build `linux/amd64` and `linux/arm64` images with SBOM and
provenance and sign the image digest with cosign. Pin a version, ideally by digest; the `latest`
tag can move. The chart is published separately and is not signed by this workflow.

Verify an image using the expected publishing workflow and ref, and GitHub's OIDC issuer. For a
manual `publish.yml` run from `main`, the expected identity is:

```bash
cosign verify ghcr.io/larueli/biblisann@sha256:<digest> \
  --certificate-identity 'https://github.com/larueli/biblisann/.github/workflows/publish.yml@refs/heads/main' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

For a release that calls the local reusable workflow, use the exact workflow ref from the trusted
release run instead of assuming it is `refs/heads/main`. Establish the expected ref independently
from a trusted release or workflow record; do not accept an identity merely because it is in the
certificate. [Fulcio uses `job_workflow_ref` as the certificate identity](https://github.com/sigstore/fulcio/blob/main/docs/oidc.md), and
[GitHub resolves a local reusable workflow from the caller's commit](https://docs.github.com/en/actions/how-tos/reuse-automations/reuse-workflows).
The repository and release pipeline have not yet been exercised on GitHub, so confirm the exact
identity and successful verification for both automatic release and manual republish before relying
on this command. Image signature verification alone does not verify the SBOM or provenance.

## Kubernetes (Helm)

```bash
helm install biblisann oci://ghcr.io/larueli/charts/biblisann --version <version> \
  --set baseUrl=https://books.example.org \
  --set database.external.existingSecret=biblisann-db   # Secret with key "database-url"
```

Use `--set database.mode=cnpg` to let the chart create a [CloudNativePG](https://cloudnative-pg.io/) cluster instead (the operator must be installed). The chart's defaults satisfy the *restricted* Pod Security Standard: non-root, read-only root filesystem, no capabilities, `RuntimeDefault` seccomp.

### Chart settings that matter

| Value | Purpose |
|-------|---------|
| `metrics.tokenSecret.name` / `.key` | An existing Secret (created by sops, sealed secrets, external-secrets...) holding the `/metrics` bearer token. It is mounted as a file and read through `BIBLISANN_METRICS_TOKEN_FILE`: the token never appears in the pod's environment. |
| `metrics.public` | `true` serves `/metrics` without a token, only when something else protects it (NetworkPolicy, ingress). |
| `tmpSizeLimit` (`256Mi`) | Size of the writable `/tmp` mounted next to the read-only root filesystem. Imports spool covers there: allow 64 MiB per concurrent import (two at a time). |
| `extraEnv`, `extraEnvFrom` | Everything in the [configuration reference](configuration.md): SMTP, S3, OIDC, `BIBLISANN_API_RATE_LIMIT`, `BIBLISANN_EMAIL_DAILY_CAP`. Put secrets in a Secret and use `_FILE` variants or `valueFrom`. |

Mail (invitations, email confirmation codes, password reset) needs SMTP settings; without them those features are off or show the link to the administrator instead.

## From source

Requires Go and Node (see `go.mod` and `web/.nvmrc`) and pnpm. The build also downloads the two models that read book covers, from PaddleOCR's model host, and checks them; the running server needs no internet for this.

```bash
make build
BIBLISANN_DATABASE_URL=postgres://... ./bin/biblisann serve
```

Database migrations run automatically at start (`BIBLISANN_MIGRATE_ON_START=false` to disable, then run `biblisann migrate`). A lock makes several replicas starting together safe.

## Compose for a real server

`deploy/compose/compose.yaml` is for development (it builds the image). For a server, start from `deploy/compose/compose.example.yaml` and `deploy/compose/minimal.env.example`, which holds only what you need to start. Every setting is listed in [`biblisann.env.example`](biblisann.env.example), which can be used as `.env` instead:

```bash
mkdir -p /path/to/biblisann/secrets && cd /path/to/biblisann
# copy compose.example.yaml and minimal.env.example here; rename minimal.env.example to .env and edit it
umask 077
pw="$(openssl rand -hex 24)"
printf '%s' "$pw" > secrets/db_password
printf 'postgres://biblisann:%s@db:5432/biblisann?sslmode=disable' "$pw" > secrets/database_url
openssl rand -base64 32 | tr -d '\n' > secrets/secret_key
docker compose -f compose.example.yaml up -d
```

Set `BIBLISANN_VERSION` in `.env` to a published release tag without the leading `v`. Set `BIBLISANN_BASE_URL` to the public HTTPS origin when using a reverse proxy. The secret key is a base64-encoded random 32-byte value, not a password. Preserve it with your backups: changing or losing it prevents decryption of existing authenticator secrets. The application can start without a key, but TOTP is unavailable; the Compose example requires the file so TOTP is ready to use.

The example runs the published image with a read-only root filesystem and no capabilities, keeps secrets in files, and publishes the port on loopback for your reverse proxy. Every setting is listed in [Configuration](configuration.md).

## Upgrade the Compose database from PostgreSQL 18 to 19

PostgreSQL cannot open the data of an older major version. If you start the new Compose file on an
existing 18 volume, the `db` container stops with an error and your data is left untouched. Move the
data with a dump and a restore. The application is down during the procedure.

The commands below are for `compose.example.yaml`. For the development stack, use
`compose.yaml` in their place.

Run each block as a whole: the commands are chained so that a failure stops before anything is
deleted or started.

1. **Before** replacing the Compose file, while the database still runs 18, stop the application and
   dump the database. Keep a copy of the old Compose file until the upgrade is verified.

   ```bash
   umask 077
   cp compose.example.yaml compose.pg18.yaml
   docker compose -f compose.example.yaml stop app &&
   docker compose -f compose.example.yaml exec -T db \
     pg_dump -U biblisann -d biblisann --format=custom > biblisann-pg18.dump &&
   docker compose -f compose.example.yaml exec -T db pg_restore -f /dev/null < biblisann-pg18.dump &&
   echo "dump is complete"
   ```

   Do not continue unless the last line printed is `dump is complete`.

2. Stop the stack, copy the old volume, and remove the original only if the copy succeeded. Volume
   names start with the Compose project name, `biblisann` by default (check with `docker volume ls`).

   ```bash
   docker compose -f compose.example.yaml down &&
   docker volume create biblisann_pgdata_18 &&
   docker run --rm -v biblisann_pgdata:/from:ro -v biblisann_pgdata_18:/to \
     postgres:18-alpine cp -a /from/. /to/ &&
   docker volume rm biblisann_pgdata
   ```

3. Replace the Compose file with the new one, start the database alone, restore in one transaction,
   then start the rest.

   ```bash
   docker compose -f compose.example.yaml up -d --wait db &&
   docker compose -f compose.example.yaml exec -T db \
     pg_restore -U biblisann -d biblisann --single-transaction < biblisann-pg18.dump &&
   docker compose -f compose.example.yaml up -d
   ```

4. Sign in and check your libraries. Then delete the copies and the dump:

   ```bash
   docker volume rm biblisann_pgdata_18
   rm biblisann-pg18.dump compose.pg18.yaml
   ```

The dump and the volume copy hold everything in the database, including password hashes and
encrypted authenticator secrets. Do not leave them in a shared or synced directory.

### If the upgrade fails

If step 1 or 2 fails, the original volume is still there: start the old Compose file again. If step
2 succeeded, go back to 18 by restoring the volume from the copy, as below. Anything written while
running 19 is lost. Never add `-v` to `down`: it also deletes the covers.

```bash
docker compose -f compose.example.yaml down &&
docker volume rm -f biblisann_pgdata &&
docker volume create biblisann_pgdata &&
docker run --rm -v biblisann_pgdata_18:/from:ro -v biblisann_pgdata:/to \
  postgres:18-alpine cp -a /from/. /to/ &&
docker compose -f compose.pg18.yaml up -d
```

To stay on 18 for now, keep `image: postgres:18-alpine` in your Compose file: it remains supported.
