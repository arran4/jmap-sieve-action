# JMAP Sieve Action

Deploy a Sieve script to a JMAP server implementing [RFC 9661](https://www.rfc-editor.org/rfc/rfc9661.html), including Stalwart. The root action deploys and verifies the stored bytes and activation; the optional `verify/` action only checks existing remote state. No external Go dependencies.

```yaml
- uses: actions/checkout@v4
- uses: arran4/jmap-sieve-action@main
  with:
    server: https://mail.example.com
    username: ${{ secrets.JMAP_USER }}
    password: ${{ secrets.JMAP_PASSWORD }}
    script: filters.sieve
```

For read-only drift detection, use `arran4/jmap-sieve-action/verify@main` with the same inputs. Pin a reviewed commit for production. Use either username/password or token, not both. The optional name defaults to the local filename. The optional account-id overrides the primary account. Activation defaults to true; activate: false preserves existing activation state. For verify, require-active: false checks only contents.

Session discovery starts at /.well-known/jmap and uses the advertised upload, API and download URLs. TLS validation is mandatory. GET redirects are allowed only between the configured server origin and an explicitly trusted origin; mutation redirects are rejected. If the server advertises a different HTTPS origin, explicitly authorize it using trusted-origin. Credentials are sent only to those origins. Do not trust a hostname you do not control. No automatic retries of mutation requests. Re-running reconciles against current state, and unchanged scripts are not uploaded again. Deployment uses ifInState to avoid overwriting concurrent changes. A failed post-write verification does not roll back the server; rerun with a known-good script to recover. Activating one script deactivates the prior active script.

## Stalwart setup

You must create a credential on the **mailbox account that owns the Sieve script**, not on an unrelated administrator account.

1. Open the Stalwart Account Manager at the canonical HTTPS hostname configured for your installation. Sign in as the target mailbox owner.
2. Open **Account → Credentials → App Passwords** for HTTP Basic authentication, or **Account → Credentials → API Keys** for Bearer authentication.
3. Choose **Create**, set a descriptive name such as GitHub Actions Sieve deployment, and select **Replace all permissions** (rather than inheriting the account's full permissions).
4. Grant the permissions in the table below. Leave the allowed IP list empty if using GitHub-hosted runners, unless you have an appropriate fixed egress address. Choose an expiry and rotation schedule suitable for your deployment.
5. Create the credential and copy the generated secret immediately. Store it in GitHub Actions repository or environment secrets (**Settings → Secrets and variables → Actions**). Never commit the secret or include it in logs.
6. Use the matching authentication inputs below. Do not provide a token and username/password together.

Use the account's self-service credential screen, not the administrator's account-editing credential list. Stalwart creates secondary credentials through separate objects.

### Required credential permissions

| Stalwart permission label | Identifier | Deploy | Verify only |
| --- | --- | --- | --- |
| Sign in to the server | authenticate | Yes | Yes |
| Sign in using email alias addresses | authenticateWithAlias | If using an alias | If using an alias |
| JMAP: Retrieve Sieve filter script details | jmapSieveScriptGet | Yes | Yes |
| JMAP: Create new Sieve filter scripts | jmapSieveScriptCreate | Yes | No |
| JMAP: Modify existing Sieve filter scripts | jmapSieveScriptUpdate | Yes | No |
| JMAP: Upload new blob data | jmapBlobUpload | Yes | No |
| JMAP: Download blob data | jmapBlobDownload | Yes | Yes |

Do not grant arbitrary blob access, blob store administration, mail import, or script deletion. These actions do not require those permissions. Permission labels can vary by Stalwart version. See the [permission reference](https://stalw.art/docs/ref/permissions/), [app passwords](https://stalw.art/docs/auth/authentication/app-password/) and [API keys](https://stalw.art/docs/auth/authentication/api-key/).

### GitHub secrets and workflow

For an app password, set JMAP_USER and JMAP_PASSWORD using `gh secret set JMAP_USER` and `gh secret set JMAP_PASSWORD` in your consuming repository. Each command prompts for its value.

For an API key, run `gh secret set JMAP_TOKEN` and paste the generated API key when prompted. The action uses Bearer authentication:

```yaml
- uses: arran4/jmap-sieve-action@main
  with:
    server: https://mail.example.com
    token: ${{ secrets.JMAP_TOKEN }}
    script: filters.sieve
```

A separate read-only verification job may use a second, more restricted credential and `arran4/jmap-sieve-action/verify@main` with the same server and script inputs. Use immutable reviewed commits for production until releases are available.

### Troubleshooting

- HTTP 401: check credential type, expiry, account identity, sign-in permission and the reverse proxy's Authorization header handling.
- HTTP 403 or a JMAP method-level error: check the account and credential permissions.
- OAuth client metadata errors in the Account Manager: open the canonical configured Stalwart HTTP hostname. Do not enable arbitrary OAuth client metadata solely to work around an incorrect hostname.
- If discovery advertises or redirects to a different HTTPS hostname you control, use the optional trusted-origin input with that origin (scheme and hostname, including port when needed). Never disable TLS verification.
- A successful deployment verifies the stored script bytes and activation; it does not exercise delivery behavior. Use [Stalwart Sieve Test Action](https://github.com/arran4/stalwart-sieve-test-action) for local fixtures.

## Testing

Run `go test ./...` locally. The TLS mock server tests the permanent blob ID differing from the temporary upload ID, repeat deployment, mismatch detection, and untrusted origins. Live-server interoperability remains to be tested.
