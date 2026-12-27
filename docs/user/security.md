# Sign-in and security

## Ways to sign in

- **Password** (Argon2id, 10 characters minimum).
- **Two-factor**: Settings > Account > Two-factor authentication shows a QR code for any authenticator app, then gives ten one-time recovery codes. Needs `BIBLISANN_SECRET_KEY` on the server.
- **Passkeys**: Settings > Account > Passkeys. A passkey replaces password and second factor. Disable with `BIBLISANN_PASSKEYS=false`.
- **Single sign-on (OIDC)**: see the [OIDC setup guide](oidc.md). To link an existing account, sign in, confirm your identity and use the linking action in Settings > Account. The provider must verify the same email address. Groups in the token become groups in Biblisann; `BIBLISANN_OIDC_GROUPS_CLAIM` selects the claim (default `groups`). When `BIBLISANN_OIDC_ADMIN_GROUP` is set, membership determines administrator status at each sign-in. When unset, OIDC sign-in does not change an existing account's administrator status.
- **Forgot password**: needs SMTP. The link works once for one hour and signs you out everywhere.

## Administrator recovery from the command line

An operator with database access can change an existing user's instance administrator status or local password. Run these commands with the same database configuration as the server; substitute the account's email address:

```sh
biblisann user admin user@example.org true
biblisann user admin user@example.org false
biblisann user password user@example.org set
biblisann user password user@example.org disable
```

For `set`, provide the new password on standard input and end input with EOF. Standard terminal input is echoed; use a protected input file or turn off terminal echo when entering it interactively. Avoid putting it in command arguments or shell history. It must meet the normal password policy. `disable` removes the local password; it does not remove OIDC identities or passkeys. Either password operation revokes existing browser sessions. Confirm the user has another usable sign-in method before disabling the password. A configured `BIBLISANN_OIDC_ADMIN_GROUP` overrides manually assigned administrator status on the user's next OIDC sign-in; when unset, OIDC does not change it.

For Compose, the same binary and database configuration are available inside the running app container. For example:

```sh
docker compose -f compose.example.yaml exec app /biblisann user admin user@example.org true
docker compose -f compose.example.yaml exec -T app /biblisann user password user@example.org set < /path/to/password-file
```

Replace the email and password file path. Protect the file and remove it securely according to your deployment's secret-handling procedures. The commands do not require an authenticated application session, but access to the container and database grants powerful operator access.

## Confirming sensitive actions (step-up)

Changing the password, turning two-factor on or off, adding or removing a passkey, creating a token, downloading a full backup and deleting the account ask you to prove who you are again, even with a valid session. You can confirm with your password (plus an authenticator or recovery code when two-factor is on), with a passkey, or by signing in again at your single sign-on provider. With single sign-on the provider is asked to sign you in again. When it reports when you signed in (`auth_time`, which OpenID Connect requires for this request) the confirmation lasts 5 minutes; when it does not, each sensitive action needs its own sign-in at the provider. The confirmation unlocks these actions for 5 minutes, for that browser session only.

API clients see `403` with the detail `step_up_required`; the answer to `GET /v1/auth/session` carries `step_up_until` while the window is open. Personal access tokens cannot perform these actions at all.

### Known limits

- Single sign-on providers that send no `auth_time` and ignore `prompt=login` give a weaker confirmation: it proves a sign-in flow just happened, not that the provider asked you again. Test your provider.
- Library administrators who are not instance administrators get the same answer for known and unknown email addresses when sharing, but a few answers (the person already has elevated access, the last administrator) and the member list still reveal that an account exists.
- Everyone who may record loans in a library sees the borrower's name, the contact name and the notes of its loans.

## Provisioning with SCIM

An administrator creates a provisioning token in Settings > Account (*Create provisioning token (SCIM)*, shown once) and gives it, with `<BASE_URL>/scim/v2`, to the identity provider. Users are created without a password (they sign in through OIDC); "delete" in the provider deactivates the account.

The Users and Groups list endpoints cap the one-based `startIndex` at 2,147,483,648, the last index supported by the database offset. Requests beyond that limit return the page at the cap.

New SCIM-created accounts without credentials or sessions can link automatically on their first
sign-in with a matching, verified provider email. Accounts provisioned before this protection was
added cannot be identified safely as such; an administrator must help their owner regain local
access and complete explicit linking. Existing OIDC identities remain linked: audit existing links,
credentials and shares for possible prior account pre-hijacking.

New email-based shares and group additions require a verified account address. An existing user
can verify it by redeeming an invitation sent to that address or by explicitly linking a matching
verified OIDC identity. Existing shares are retained and should be reviewed by administrators.

## AI assistants (MCP) with OAuth

MCP clients that support OAuth find the server by themselves (`/.well-known/oauth-protected-resource/mcp`), identify themselves with a published client metadata document (or register), and send you to an authorization screen where you choose read-only or read-write and optionally limit the libraries. The resulting token works on `/mcp` only. Refresh tokens work once; if one is ever presented twice, the whole authorization is revoked and the client has to ask you again. Personal access tokens (Settings) remain available for scripts.

To connect an assistant, give it one address: `https://<your server>/mcp` (Streamable HTTP). `BIBLISANN_BASE_URL` must be the address the assistant uses, over HTTPS unless it runs on the same machine. A client identified by a web address is shown on the authorization screen as "Published by". Browsers on other sites cannot call `/mcp`.

## OPDS

A calendar/catalog feed token (Settings > Account > Access tokens > *Create calendar feed*) also opens `/opds/<token>/`, a read-only OPDS catalog of your libraries for catalog apps. It lists metadata and covers; Biblisann does not host book files.

## Metadata providers

Default: BnF and Open Library. Also available by name: `google`, `loc`, `k10plus`, `static` and your own addons (see `docs/dev/addons.md`). Each lookup sends the ISBN to the providers in use.

Outbound HTTPS requests cannot redirect to HTTP. Requests carrying credentials or a body cannot
redirect to a different origin; configure the final service URL when an integration needs one.

## Language models

A language model is optional and off unless the operator sets `BIBLISANN_LLM_PROVIDER` ([ADR 0036](https://github.com/larueli/biblisann/blob/main/docs/adr/0036-recommendations-and-photo-import.md)). Your reading is not sent unless you agreed on the **Discover** screen, which names the host and lists what is sent. Shelf photos are asked for each time (see below). The model gets no tools and cannot change anything: its answer is read as data, and book titles typed by others could try to steer what it suggests. The configured address, and only it, may be private; redirects from it are not followed. "Your libraries" includes those shared with you. Independently of the model, **Search** sends the names of authors you graded highly, and any title and author the model proposed, to Open Library. Restoring a backup also restores the agreements as they were then.

Shelf photos are off unless the operator also names a vision model (`BIBLISANN_LLM_VISION_MODEL`). The screen names the host before you pick a photo; only that photo is sent (the app turns it upright first), reduced to 2048 pixels and stripped of its metadata (including any location). Biblisann does not keep it, but the model's operator may: check their terms. What the model reads is shown for you to correct; nothing is added without that. Each user may send 20 photos a day; there is no limit for the whole server, so where anyone can register, set a spending limit with the model's provider.

## Single sign-on and two-factor

When you sign in through OIDC, your identity provider is the authentication factor: Biblisann does not ask for its own authenticator code. Enforce multi-factor authentication at the provider.

## The secret key (`BIBLISANN_SECRET_KEY`)

The key seals authenticator secrets and Hardcover tokens in the database. Treat it like the database password: keep it with your other secrets and back it up **separately** from database backups (a backup does not contain it).

Biblisann checks it at every start and **refuses to start** when:

- it is not set but users have two-factor authentication or a Hardcover link (starting anyway would let accounts sign in without their second factor);
- it does not open the data sealed earlier (a different key than before).

The error names the problem and never prints the key. The fix is to start with the original key. If the key is truly lost, the sealed data cannot be recovered: delete it on purpose (`DELETE FROM user_totp;` and `DELETE FROM hardcover_links;` in PostgreSQL, then affected users enrol again), and only then start without or with a new key. While the server is running with two-factor users but no key, signing in is refused for them rather than skipping the second factor.
