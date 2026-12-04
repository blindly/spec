---
created: 2026-12-03
id: IDEA-001
status: new
title: Close REQ-008 with web interface authentication
type: idea
---

# Close REQ-008 with web interface authentication

## Notes

REQ-008 is still untraced, and `spec web` has no authentication when exposed
beyond loopback. ADR-002 proposes token-in-URL/cookie authentication with a
simpler insecure-bind fallback. Review and accept or revise that ADR, then
promote this into the feature that implements REQ-008.
