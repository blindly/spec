---
created: 2026-12-03
id: IDEA-001
status: new
title: Close REQ-008 with web interface authentication
type: idea
---

# Close REQ-008 with web interface authentication

## Notes

REQ-008 is still untraced, and `spec web` has no authentication. The current
preferred direction in ADR-002 is htaccess-like HTTP Basic Auth implemented
inside the Go server: generate a high-entropy random password on each launch,
print it with fixed username `spec`, and let the browser's native auth prompt
handle login. No custom login form, cookie, session store, or persistent
password file is needed. Keep the independent CSRF token. Review and accept
or revise ADR-002, then promote this into the feature implementing REQ-008.
