---
created: 2026-12-22
id: IDEA-028
status: discarded
title: Switch version stamp to YEAR.WEEK.NUMBER
type: idea
---

# Switch version stamp to YEAR.WEEK.NUMBER

## Notes

Replace `<major>.<yy>.<mm>-build-<ddhhmm>` (e.g. `1.26.12-build-201838`)
with `YEAR.WEEK.NUMBER` (e.g. `2026.52.1`).

Rejected 2026-12-22 after review: the current stamp is self-ordering and
stateless (the "counter" is a timestamp), fixed-width so lexical sort is
monotonic, and more precise (month/day/hour/minute). A per-week sequence
needs bookkeeping to assign, breaks lexical order unpadded
(`2026.52.10` < `2026.52.9`), and hits ISO-week edge cases (Dec 29–31 can
stamp the *next* year's week 01). If weekly cadence legibility ever
matters, the cheaper variant is `2026.W52-build-<hhmm>` — week readable,
timestamp ordering kept.
