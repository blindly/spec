---
covers: [internal/web/render.go, internal/cmdweb/web.go, internal/cmdweb/web_test.go, apply_drift_test.go, drift_docs_test.go, internal/cmdreview/drift_test.go, internal/cmdspec/apply_drift_test.go, internal/cmdweb/drift_test.go, internal/cmddoc/help.go, README.md]
created: 2026-12-03
depends_on: ADR-002
id: FEAT-062
promoted_from: IDEA-001
status: implemented
title: Web interface authentication
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Web interface authentication

## Summary

Require HTTP Basic Auth for every `spec web` route. At startup, generate a
fresh high-entropy password, print it with the fixed username `spec`, and
let the browser's native authentication prompt handle login. The password is
ephemeral, never persisted, and independent of the existing CSRF token.

## Motivation

REQ-008 requires the web UI to prevent unauthorized users from reading or
modifying specs. Today anyone who can reach the bound port can do both;
the form token only protects write endpoints against cross-site request
forgery. This is especially dangerous when `web_host` is `0.0.0.0`, but
loopback is also not an authorization boundary on multi-user machines.

## Requirements

Addresses: REQ-008

## Design

- On startup, generate two independent 128-bit random hex tokens with
  `crypto/rand`: one for HTTP Basic Auth and one for the existing form
  CSRF checks. Failure to generate secure randomness prevents startup.
- Print the bound URL and credentials once:

  ```text
  Serving on http://<host>:<port>
  Web auth: user "spec", password "<password>"
  ```

- Use fixed username `spec`. Missing or incorrect credentials receive
  `401 Unauthorized` with `WWW-Authenticate: Basic realm="spec"`.
  Credential comparison uses `crypto/subtle` constant-time comparison.
- Authentication wraps the entire handler, so pages, write endpoints, and
  static assets all require valid credentials. There is no unauthenticated
  login form, cookie session, persistent password file, or plaintext
  configured password.
- `spec web` has no unauthenticated mode. Loopback binds are authenticated
  too because other local users may be able to connect without being able
  to read the repository.
- The existing per-process form token remains independent and is still
  required for write operations, since browsers automatically send Basic
  Auth credentials.
- README and command help document the ephemeral credentials and the
  plain-HTTP limitation: use SSH tunneling or a TLS proxy on untrusted
  networks.

## Acceptance Criteria

- [x] Requests without credentials receive 401 plus the Basic challenge on
  pages and assets.
- [x] Requests with the wrong username or password receive 401; valid
  `spec`/password credentials reach the requested page.
- [x] Valid authentication does not bypass CSRF: a write with a bad form
  token still receives 403.
- [x] `cmdWeb` prints the fixed username and generated password, uses
  distinct Basic Auth and CSRF tokens, and passes the password to the
  handler.
- [x] Randomness generation errors fail startup rather than disabling or
  weakening authentication.
- [x] Tests cover unauthenticated, wrong-credential, authenticated,
  CSRF-independent, and static-asset requests.
- [x] README/help document the authentication behavior and plain-HTTP
  limitation.
