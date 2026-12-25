# Security policy

## Reporting a vulnerability

Please report vulnerabilities privately through this repository's
**GitHub Security Advisories** ("Report a vulnerability" under the
Security tab). Do not open a public issue for a vulnerability.

Vault-integrity bugs are the highest priority: any case where a damaged
V14-coded word decodes to a wrong value *without* being flagged, any case
where ZChip Auto modifies a user's original file, and any case where the
router serves an uncertified kernel, should be reported on this route.

## Supported versions

ZChip 0.1.x — the current release line. ZChip is built on ZMath Code
0.1.8; vulnerabilities in the engine itself belong to the
[ZMath-Code](https://github.com/ResearchForumOnline/ZMath-Code) project.

## Design commitments relevant to security

- No telemetry by default; no network calls in the Auto edition's
  certified paths.
- Original model files are never modified; conversion is an explicit
  user action, and damage beyond repair is a strict error with fallback
  to the original — never a best guess.
- Every routed result is verified exact against the stored form; a
  mismatch falls back instantly.
