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

Session discovery starts at /.well-known/jmap and uses the advertised upload, API and download URLs. TLS validation is mandatory; redirects are rejected. If the server advertises a different HTTPS origin, explicitly authorize it using trusted-origin. Credentials are sent only to those origins. No automatic retries of mutation requests. Re-running reconciles against current state, and unchanged scripts are not uploaded again. Deployment uses ifInState to avoid overwriting concurrent changes. A failed post-write verification does not roll back the server; rerun with a known-good script to recover. Activating one script deactivates the prior active script.

## Stalwart

Create an app password in Account > Credentials > App Passwords. Grant sign-in, Sieve get/create/update, and blob upload/download; for read-only verification grant only sign-in, Sieve get, and blob download. Add alias sign-in only if needed. No administrative access is required. This checks deployed bytes, not message-processing behavior. Run interpreter-based tests separately.

## Testing

Run `go test ./...` locally. The TLS mock server tests the permanent blob ID differing from the temporary upload ID, repeat deployment, mismatch detection, and untrusted origins. Live-server interoperability remains to be tested.
