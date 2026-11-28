# Single sign-on with OIDC

Biblisann supports one configured OpenID Connect issuer. It uses discovery, the authorization-code flow with PKCE S256, and a confidential client. Register this exact redirect URI with the provider:

```text
https://books.example.org/v1/auth/oidc/callback
```

Replace the origin with `BIBLISANN_BASE_URL`, without a trailing slash. Set the following on Biblisann and restart it:

```text
BIBLISANN_BASE_URL=https://books.example.org
BIBLISANN_OIDC_ISSUER=https://identity.example.org/application/o/biblisann/
BIBLISANN_OIDC_CLIENT_ID=biblisann
BIBLISANN_OIDC_CLIENT_SECRET_FILE=/run/secrets/oidc_client_secret
BIBLISANN_OIDC_SCOPES=openid,email,profile
BIBLISANN_OIDC_AUTO_CREATE=true
```

The issuer shown is an Authentik example; use the exact issuer in your provider's discovery document, including its trailing slash if present. The secret file must be mounted and readable by Biblisann; alternatively set `BIBLISANN_OIDC_CLIENT_SECRET` directly, never both forms. If scopes are omitted, Biblisann requests `openid,email,profile,groups`; when configuring scopes explicitly, include `openid` and any scope that supplies the claims you need. Automatic creation is independent of local registration. For a new identity, the ID token must include a nonempty `sub`, an email and `email_verified=true`. Existing local accounts require explicit linking from Settings; a newly SCIM-provisioned account without credentials or sessions can be claimed with its verified email.

Discovery, token exchange and signing-key requests use the outbound HTTP policy: destinations resolving to private, loopback or other non-public addresses are blocked, including redirects. The identity provider must be reachable at permitted addresses by the Biblisann server. Browser access alone does not prove server-side connectivity.

## Groups and administrators

Group sync is optional. Biblisann reads the top-level ID-token claim named by `BIBLISANN_OIDC_GROUPS_CLAIM` (default `groups`), as a list of strings or a space/comma-separated string. Configure the provider to include that claim in the **ID token**, not only UserInfo or the access token. A missing claim is treated as an empty group list and removes the user's externally managed memberships at sign-in. Test the claim before enabling group sync for existing users.

Optionally set `BIBLISANN_OIDC_ADMIN_GROUP` to the exact group name or path in the claim. When set, membership determines instance administrator status on each OIDC sign-in; absence removes it. When unset, OIDC does not change an existing account's administrator flag. Choose unique group identifiers; if using paths, use the complete path. See [administrator recovery](security.md#administrator-recovery-from-the-command-line) for local administration.

## Authentik example

1. Create an OAuth2/OIDC provider with a confidential client, an authorization flow, an invalidation flow and a signing key. Permit the authorization-code grant and set the redirect URI above with strict matching. Create an application attached to the provider and restrict access with policies as appropriate.
2. Assign the built-in `openid`, `email` and `profile` scope mappings. Enable **Include claims in id_token** so Biblisann receives the claims. Authentik's default profile mapping includes a `groups` claim; check the ID token for your installation and requested scopes. If you use different mappings, ensure the selected group claim is present in the ID token.
3. Copy the provider's client ID, client secret and exact issuer from its discovery metadata into the Biblisann configuration. The per-application issuer commonly has the form `https://identity.example.org/application/o/biblisann/`.
4. Ensure the email mapping reports `email_verified=true` only for addresses that have actually been verified. Authentik documents how to [verify email addresses](https://docs.goauthentik.io/add-secure-apps/providers/oauth2/verify-email-address/) and how to replace its email mapping. An expression that always returns `True` is appropriate only if a separate trusted process verifies every current address and prevents unverified changes. Do not assign both the default and custom email mappings to the provider.

For example, only when that external verification guarantee holds, a replacement `email` scope mapping can return:

```python
return {"email": request.user.email, "email_verified": True}
```

See [Authentik property mappings](https://docs.goauthentik.io/add-secure-apps/providers/property-mappings/) for how scopes and ID-token claims interact. The sample settings are a starting point; test them with your deployed Authentik version.

## Keycloak example

1. In a realm, create an OpenID Connect client named `biblisann`. Enable client authentication and the standard authorization-code flow; use the client secret from the Credentials tab. Register the exact callback URI above as a valid redirect URI. Require PKCE S256 where the client policy allows it.
2. Make the standard `email` and `profile` client scopes available and ensure the user's email is verified. Check that the ID token contains `email` and `email_verified`.
3. If group synchronization is needed, add a **Group Membership** protocol mapper to a client scope applied to this client. Set the token claim name to `groups`, enable inclusion in the ID token and use full group paths to distinguish nested groups. Configure `BIBLISANN_OIDC_ADMIN_GROUP` with the exact path when desired. Keycloak's nested organization claims are not a top-level string list and cannot be used directly as the groups claim.
4. Set `BIBLISANN_OIDC_ISSUER` to the realm issuer, for example `https://identity.example.org/realms/library`, and configure the client ID and secret. Check the exact issuer using the realm's discovery document.

See the [Keycloak server administration guide](https://www.keycloak.org/docs/latest/server_admin/) for client and mapper settings. Menu names can differ by version. Neither example has been validated against a live provider as part of this documentation change.
