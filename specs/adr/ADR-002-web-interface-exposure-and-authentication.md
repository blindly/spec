---
covers: [internal/web/render.go, internal/cmdweb/web.go]
created: 2026-11-01
id: ADR-002
status: accepted
title: Web interface exposure and authentication
type: adr
---

# Web interface exposure and authentication

## Context

`spec web` binds to `web_host` (default `127.0.0.1`), and users can set it
to `0.0.0.0` to reach the UI from other machines. The UI has no
authentication:

- All pages, including spec contents, README, and agent docs, are readable
  by anyone who can reach the port.
- Write forms carry a per-process token. It stops other websites from
  submitting forms in the user's browser (CSRF), but it's embedded in the
  page, so anyone who can load the page can also submit edits.

So binding to `0.0.0.0` gives everyone on the network read and write
access to the specs. REQ-008 says the web UI must not allow that.

Options:

- **A. Loopback only.** Refuse non-loopback binds. Remote access goes
  through an SSH tunnel (`ssh -L 8080:localhost:8080 host`) or a reverse
  proxy that handles auth.
- **B. Loopback by default, with an explicit opt-in.** Allow non-loopback
  binds only with `--insecure-bind` (or `web_insecure: true`) and print a
  warning that the UI is unauthenticated.
- **C. Built-in ephemeral shared-secret auth.** Generate a random
  high-entropy password at startup and print it with a fixed username.
  Require HTTP Basic Auth, so the browser supplies its native login prompt;
  no custom login form, cookie, session store, or persistent password file
  is needed. This is htaccess-like authentication implemented inside the
  single Go binary, not literal Apache `.htaccess` configuration.
- **D. Keep the current behavior and document the risk.**

## Decision

Proposed: **C**, falling back to **B** if C turns out too heavy.

At startup, `spec web` generates a fresh password with `crypto/rand` — at
least 128 bits, URL-safe — and prints it with the fixed username `spec`.
Every route requires HTTP Basic Auth by default, including loopback binds,
because loopback is not an authorization boundary on multi-user machines.
Requests without valid credentials receive `401 Unauthorized` and a
`WWW-Authenticate: Basic realm="spec"` challenge. Password comparison uses
constant-time comparison. The password is never persisted or written to
spec files.

Non-loopback operation must never be unauthenticated by default. If local
convenience proves important, an explicit insecure loopback opt-out can be
considered during implementation, but it must not weaken the non-loopback
default.

Authentication does not replace CSRF protection. Browsers automatically
send Basic Auth credentials, so write forms keep their independent
per-process CSRF token.

## Consequences

- Binding to `0.0.0.0` stops exposing specs to anyone on the network who
  does not have the current password.
- Users copy a new random password each time `spec web` restarts. Browser
  password prompts and caching are less polished than a custom login form,
  and logging out of Basic Auth is awkward, but the implementation stays
  small and dependency-free.
- The password is sent with every request in the `Authorization` header.
  It is only base64-encoded, not encrypted; over plain HTTP it can still be
  observed by someone who can sniff the network. Use an SSH tunnel or a
  TLS proxy on untrusted networks.
- A high-entropy ephemeral password makes online brute-force attacks
  impractical without introducing rate-limiting state. If a shorter
  human-typeable password is ever offered, throttling must be reconsidered.
- This isn't real user management: anyone holding the password has full
  access.
- Choosing A or B instead would be simpler in different ways, but A would
  break the current `web_host: 0.0.0.0` workflow and B would leave an
  explicitly insecure mode to reason about.
- Once accepted, implement it as a feature spec that addresses REQ-008.
